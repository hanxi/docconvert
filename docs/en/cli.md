# Command line tool

[简体中文](../cli.md) · English

The `docconvert` command reuses the conversion library to turn documents into PDF and to apply common PDF tools. It embeds Noto Sans SC as the Chinese fallback font and needs no setup.

## Install

Download the archive for your platform from [Releases](https://github.com/hanxi/docconvert/releases) and unpack it:

| File | Platform |
| --- | --- |
| `docconvert_<version>_linux_amd64.tar.gz` | Linux x86-64 |
| `docconvert_<version>_linux_arm64.tar.gz` | Linux ARM64 |
| `docconvert_<version>_linux_386.tar.gz` | Linux x86 32-bit |
| `docconvert_<version>_linux_arm.tar.gz` | Linux ARMv7 |
| `docconvert_<version>_darwin_amd64.tar.gz` | macOS Intel |
| `docconvert_<version>_darwin_arm64.tar.gz` | macOS Apple Silicon |
| `docconvert_<version>_windows_amd64.zip` | Windows x86-64 |
| `docconvert_<version>_windows_arm64.zip` | Windows ARM64 |

`SHA256SUMS` lists the checksum of every archive. With Go 1.26.1 or later you can also install from source:

```sh
go install github.com/hanxi/docconvert/cmd/docconvert@latest
```

## Convert to PDF

```sh
docconvert convert report.docx                  # writes report.pdf
docconvert convert a.docx b.xlsx -o out/        # writes each PDF into out/
docconvert convert scan1.png scan2.png -o scan.pdf   # merges PNGs into one PDF
docconvert convert notes.txt -paper A5          # lays text out on A5
```

Supported input formats:

| Extension | Behaviour |
| --- | --- |
| doc, docx, xls, xlsx, ppt, pptx | The same Office conversion and font fallback as the library |
| ofd | Uses the embedded fallback font |
| txt | Laid out on the paper from `-paper`, A4 by default |
| png | Page size follows `-dpi`, 300 by default. Several PNGs become one PDF |
| jpg, jpeg | Page size equals the pixel size (1 pixel = 1 point). Each image is written separately |

`convert` flags:

| Flag | Description |
| --- | --- |
| `-o` | Output PDF file or an existing directory. A trailing path separator creates the directory. `-` writes to standard output |
| `-font` | TrueType font that replaces the embedded Chinese fallback font |
| `-paper` | Paper for text files: A4, A5, A3, A2, A1, Letter, Legal, 5inch, 6inch, 7inch, 8inch, 10inch |
| `-dpi` | Resolution of PNG files, 1 to 2400 |
| `-q` | Do not print layout change warnings |

Without `-o`, the PDF is written next to the input with a `.pdf` extension. Output is written to a temporary file and renamed on success, so a failure never leaves a partial PDF. An output never replaces an input, and two inputs that would write the same output are rejected. Overwriting a file keeps its permissions, new files follow the umask, and targets such as symbolic links, devices, and FIFOs are written in place instead of replaced. PNG files cannot be mixed with other formats in one command.

When an Office document reports `layout_changed`, the command prints a notice and exits with status 0. Review the PDF before printing. Other warnings, such as missing glyphs or formula results, end with an error.

## PDF tools

Each tool reads one PDF and writes one PDF. Input `-` reads standard input and output `-` writes standard output. A tool refuses to write its output over its input.

```sh
docconvert watermark -text "Internal" input.pdf output.pdf
docconvert scale -percent 80 input.pdf output.pdf
docconvert repair input.pdf output.pdf
docconvert reverse-even -paper A4 input.pdf output.pdf
docconvert watermark -text "Internal" input.pdf - | docconvert scale -percent 80 - output.pdf
```

| Command | Description |
| --- | --- |
| `watermark -text TEXT` | Tiles a text watermark. `-font` replaces the watermark font |
| `scale -percent 10..400` | Scales and centers page content while keeping the page size |
| `repair` | Repairs a PDF and restores missing Chinese glyphs with the embedded font. `-font` replaces the fallback |
| `reverse-even -paper` | Extracts even pages in reverse order for manual duplex printing. An odd page count starts with a blank sheet back sized by `-paper` |

## Exit status

| Status | Meaning |
| --- | --- |
| 0 | Success, possibly with layout change warnings |
| 1 | Conversion or I/O failure. The reason is written to standard error |
| 2 | Invalid arguments. Run `docconvert <command> -h` for the flags |

## Limits

- Office and JPEG inputs are limited to 64 MiB, as in the library.
- The command uses the complete font set of the library, so the executable is large.
- The embedded Noto Sans SC is distributed under the [SIL Open Font License 1.1](../../cmd/docconvert/fonts/NotoSansSC-OFL.txt). The archives include the license.
