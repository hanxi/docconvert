# Command line tool

[简体中文](../cli.md) · English

The `docconvert` command reuses the conversion library to turn documents into PDF and to apply common PDF tools. It embeds no font: conversion uses a Chinese font installed on the system, or the font given with `-font`.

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
docconvert convert -notes -hidden-slides slides.odp
docconvert convert -password-stdin budget.ods     # read a password from a pipe
docconvert convert report.docx                  # writes report.pdf
docconvert convert a.docx b.xlsx -o out/        # writes each PDF into out/
docconvert convert scan1.png scan2.png -o scan.pdf   # merges PNGs into one PDF
docconvert convert notes.txt -paper A5          # lays text out on A5
```

Supported input formats:

| Extension | Behaviour |
| --- | --- |
| doc, docx, xls, xlsx, ppt, pptx, odt, ods, odp | The same Office conversion and font fallback as the library. Needs a font |
| ofd | Needs no font |
| txt | Laid out on the paper from `-paper`, A4 by default. Needs a font |
| png | Page size follows `-dpi`, 300 by default. Several PNGs become one PDF. Needs no font |
| jpg, jpeg | Page size equals the pixel size (1 pixel = 1 point). Each image is written separately. Needs no font |

`convert` flags:

| Flag | Description |
| --- | --- |
| `-o` | Output PDF file or an existing directory. A trailing path separator creates the directory. `-` writes to standard output |
| `-font` | Chinese fallback font. A system font is used when omitted. See [Fonts](#fonts) |
| `-paper` | Paper for text files: A4, A5, A3, A2, A1, Letter, Legal, 5inch, 6inch, 7inch, 8inch, 10inch |
| `-dpi` | Resolution of PNG files, 1 to 2400 |
| `-q` | Do not print layout change warnings or the system font in use |

Without `-o`, the PDF is written next to the input with a `.pdf` extension. Output is written to a temporary file and renamed on success, so a failure never leaves a partial PDF. An output never replaces an input, and two inputs that would write the same output are rejected. Overwriting a file keeps its permissions, new files follow the umask, and targets such as symbolic links, devices, and FIFOs are written in place instead of replaced. PNG files cannot be mixed with other formats in one command.

When an Office document reports `layout_changed`, the command prints a notice and exits with status 0. Review the PDF before printing. Other warnings, such as missing glyphs or formula results, end with an error.

## Fonts

Office, text, watermark, and repair conversion need a font. Release archives embed none, which keeps them small, and the command resolves a font in this order:

1. The file given with `-font PATH`.
2. A system font: well known locations first (WenQuanYi and Droid Sans Fallback on Linux, PingFang and Heiti on macOS, Microsoft YaHei and SimSun on Windows), then every file reported by `fc-list`.

A system font must be a TrueType-outline font with Chinese glyphs (`.ttf` or `.ttc`). A `.ttc` collection is reduced to its Simplified Chinese face. **OpenType/CFF fonts are not supported** (such as the Noto Sans CJK `.ttc` common on Linux) and are skipped, because the PDF writers of the library accept `glyf` outlines only.

When no usable font is found, Office and txt inputs of `convert`, `watermark`, and `repair` exit with status 1 and ask for `-font`. OFD, PNG, and JPEG need no font. A system font chosen automatically is reported on standard error; `-q` turns that off.

```sh
docconvert convert -notes -hidden-slides slides.odp
docconvert convert -password-stdin budget.ods     # read a password from a pipe
docconvert convert report.docx -font /path/NotoSansSC-Regular.ttf
docconvert watermark -text "Internal" -font /path/NotoSansSC-Regular.ttf input.pdf output.pdf
```

Font files are limited to 24 MiB. Because a system font is used, layout can differ from the default library build with its complete bundled font set.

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
| `watermark -text TEXT` | Tiles a text watermark. `-font` sets the watermark font, `-q` hides the system font in use |
| `scale -percent 10..400` | Scales and centers page content while keeping the page size |
| `repair` | Repairs a PDF and restores missing Chinese glyphs. `-font` sets the fallback font |
| `reverse-even -paper` | Extracts even pages in reverse order for manual duplex printing. An odd page count starts with a blank sheet back sized by `-paper` |

## Exit status

| Status | Meaning |
| --- | --- |
| 0 | Success, possibly with layout change warnings |
| 1 | Conversion or I/O failure. The reason is written to standard error |
| 2 | Invalid arguments. Run `docconvert <command> -h` for the flags |

## Limits

- Office and JPEG inputs are limited to 64 MiB, as in the library.
- Release archives are built with `-tags minimal_fonts` and omit the optional font sets of the library. The executable is about 52 MB.
- With a system font, layout can differ from the regression baseline of the default library build.
