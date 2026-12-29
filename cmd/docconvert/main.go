// Command docconvert converts documents to PDF and applies common PDF
// tools from the terminal. It reuses the docconvert library unchanged.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

// errUsage marks argument errors, which exit with status 2 instead of 1.
var errUsage = errors.New("usage error")

const usageText = `Usage:

  docconvert convert [flags] <input...>        Convert documents or images to PDF
  docconvert watermark -text TEXT <in> <out>  Stamp a text watermark on a PDF
  docconvert scale -percent N <in> <out>       Scale page content of a PDF
  docconvert repair <in> <out>                  Repair a PDF and restore missing CJK glyphs
  docconvert reverse-even [flags] <in> <out>   Reverse even pages for manual duplex
  docconvert version                           Print the version

Convertible formats: doc docx xls xlsx ppt pptx odt ods odp ofd txt png jpg jpeg

Office, text and watermark conversion need a TrueType font with Chinese
glyphs. A system font is used unless -font PATH is given.

Run "docconvert <command> -h" for the flags of a command.
`

func main() {
	// The library opens a pdfcpu context. Use in-memory defaults so the
	// command never writes a configuration directory under the user's home.
	api.DisableConfigDir()
	// Third-party readers log progress through the standard logger. The
	// command reports results on stderr itself, so keep that noise out.
	log.SetOutput(io.Discard)
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return 2
	}
	var err error
	switch args[0] {
	case "convert":
		err = convertCommand(args[1:])
	case "watermark":
		err = watermarkCommand(args[1:])
	case "scale":
		err = scaleCommand(args[1:])
	case "repair":
		err = repairCommand(args[1:])
	case "reverse-even":
		err = reverseEvenCommand(args[1:])
	case "version":
		fmt.Printf("docconvert %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return 0
	case "help", "-h", "--help":
		fmt.Print(usageText)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "docconvert: unknown command %q\n\n", args[0])
		fmt.Fprint(os.Stderr, usageText)
		return 2
	}
	if err == nil {
		return 0
	}
	if errors.Is(err, errUsage) {
		fmt.Fprintln(os.Stderr, "docconvert:", err)
		return 2
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	fmt.Fprintln(os.Stderr, "docconvert:", err)
	return 1
}

// parseFlags parses a subcommand with flags allowed after positional
// arguments. Usage problems are reported as errUsage.
func parseFlags(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(os.Stderr)
	var positionals []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return err
			}
			return fmt.Errorf("%w: %v", errUsage, err)
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		// The standard flag package stops at the first positional argument.
		// Keep it and resume parsing the remaining flags.
		positionals = append(positionals, rest[0])
		args = rest[1:]
	}
	return fs.Parse(append([]string{"--"}, positionals...))
}

func usageError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errUsage, fmt.Sprintf(format, args...))
}

// convertFile opens input, writes the converted PDF to output through a
// temporary file and keeps the output only when write succeeds. Input "-"
// is copied to a temporary file because the library needs a seeker.
func convertFile(input, output string, write func(src *os.File, size int64, dst io.Writer) error) error {
	var src *os.File
	var err error
	if input == "-" {
		src, err = copyToTempFile(os.Stdin)
	} else {
		src, err = os.Open(input)
	}
	if err != nil {
		return err
	}
	defer func() {
		name := src.Name()
		src.Close()
		if input == "-" {
			os.Remove(name)
		}
	}()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", input)
	}
	return writeOutput(output, func(dst io.Writer) error { return write(src, info.Size(), dst) })
}

// copyToTempFile spools src to a temporary file positioned at its start.
func copyToTempFile(src io.Reader) (*os.File, error) {
	tmp, err := os.CreateTemp("", "docconvert-*.in")
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, err
	}
	return tmp, nil
}

// commandContext cancels work on an interrupt so partial output is removed.
func commandContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// writeOutput writes to standard output for "-" and to a file otherwise.
func writeOutput(target string, write func(io.Writer) error) error {
	if target == "-" {
		return write(os.Stdout)
	}
	return writePDF(target, write)
}

// writePDF writes target through a temporary file in the same directory so a
// failed conversion never leaves a partial PDF behind. An existing target
// keeps its permissions. A target that is not a regular file, such as a
// device, FIFO or symbolic link, is written in place instead of replaced.
func writePDF(target string, write func(io.Writer) error) error {
	if info, err := os.Lstat(target); err == nil && !info.Mode().IsRegular() {
		file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE, 0o666)
		if err != nil {
			return err
		}
		return errors.Join(write(file), file.Close())
	}
	// The temporary file already follows the umask. An existing target keeps
	// its own permissions instead.
	mode := os.FileMode(0)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := createTemp(filepath.Dir(target), "."+filepath.Base(target)+"-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := write(tmp); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if mode != 0 {
		if err := os.Chmod(name, mode); err != nil {
			os.Remove(name)
			return err
		}
	}
	return os.Rename(name, target)
}

// createTemp creates a new file in dir whose permissions follow the umask.
func createTemp(dir, prefix string) (*os.File, error) {
	for range 10000 {
		name := filepath.Join(dir, fmt.Sprintf("%s%x.tmp", prefix, rand.Uint64()))
		file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return file, err
	}
	return nil, fmt.Errorf("cannot create a temporary file in %s", dir)
}
