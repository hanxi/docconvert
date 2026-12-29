# 命令行工具

简体中文 · [English](en/cli.md)

`docconvert` 命令行工具直接复用转换库，把文档转为 PDF，并提供常用的 PDF 处理。它不内嵌字体，转换时使用系统里的中文字体，也可以用 `-font` 指定。

## 安装

在 [Releases](https://github.com/hanxi/docconvert/releases) 下载对应平台的压缩包，解压后即可使用：

| 文件 | 平台 |
| --- | --- |
| `docconvert_<版本>_linux_amd64.tar.gz` | Linux x86-64 |
| `docconvert_<版本>_linux_arm64.tar.gz` | Linux ARM64 |
| `docconvert_<版本>_linux_386.tar.gz` | Linux x86 32 位 |
| `docconvert_<版本>_linux_arm.tar.gz` | Linux ARMv7 |
| `docconvert_<版本>_darwin_amd64.tar.gz` | macOS Intel |
| `docconvert_<版本>_darwin_arm64.tar.gz` | macOS Apple Silicon |
| `docconvert_<版本>_windows_amd64.zip` | Windows x86-64 |
| `docconvert_<版本>_windows_arm64.zip` | Windows ARM64 |

`SHA256SUMS` 列出每个压缩包的校验值。已安装 Go 1.26.1 或更新版本时也可从源码安装：

```sh
go install github.com/hanxi/docconvert/cmd/docconvert@latest
```

## 转换为 PDF

```sh
docconvert convert -notes -hidden-slides 演示.odp
docconvert convert -password-stdin 预算.ods  # 从管道读取密码
docconvert convert 报告.docx                 # 输出到 报告.pdf
docconvert convert a.docx b.xlsx -o out/     # 每个文件输出到 out/ 目录
docconvert convert 扫描1.png 扫描2.png -o 扫描.pdf   # 多张 PNG 合成一个多页 PDF
docconvert convert 说明.txt -paper A5       # 文本按 A5 排版
```

支持的输入格式：

| 扩展名 | 说明 |
| --- | --- |
| doc、docx、xls、xlsx、ppt、pptx、odt、ods、odp | 与库相同的 Office 转换和字体回退，需要字体 |
| ofd | 不需要字体 |
| txt | 按 `-paper` 指定的纸张排版，默认 A4，需要字体 |
| png | 按 `-dpi` 计算页面尺寸，默认 300，多张 PNG 合成一个 PDF，不需要字体 |
| jpg、jpeg | 页面尺寸等于图片像素（1 像素 = 1 磅），每张图片单独输出，不需要字体 |

`convert` 参数：

| 参数 | 说明 |
| --- | --- |
| `-o` | 输出 PDF 文件或已存在的目录。以路径分隔符结尾时会创建该目录。`-` 写入标准输出 |
| `-font` | 中文回退字体，未指定时使用系统字体。见[字体](#字体) |
| `-paper` | 文本文件的纸张：A4、A5、A3、A2、A1、Letter、Legal、5inch、6inch、7inch、8inch、10inch |
| `-dpi` | PNG 图片的分辨率，1 到 2400 |
| `-q` | 不打印版式变化警告和所用的系统字体 |

没有 `-o` 时，输出文件与输入文件同目录、同名，扩展名改为 `.pdf`。转换先写临时文件，成功后才改名，失败不会留下不完整的 PDF。输出不会覆盖输入文件；两个输入产生同名输出时命令报错。覆盖已有文件时保留其权限位，新文件遵循 umask；符号链接、设备和命名管道等目标直接写入，不被替换。PNG 不能与其他格式混在一次命令中。

Office 文档出现 `layout_changed` 警告时，命令打印提示并以状态 0 结束，打印前请预览结果。其他警告（如缺少字形或公式结果）会以错误结束。

## 字体

Office、文本、水印和修复需要字体。发布包不内嵌字体，体积因此小得多，转换时按以下顺序取字体：

1. `-font PATH` 指定的字体文件。
2. 系统字体：先查各平台常见位置（Linux 的文泉驿和 Droid Sans Fallback、macOS 的苹方和黑体、Windows 的微软雅黑和宋体），再用 `fc-list` 遍历 fontconfig 报告的文件。

系统字体必须是带中文字形的 TrueType 轮廓字体（`.ttf` 或 `.ttc`）。`.ttc` 集合会自动选简体字面。**OpenType/CFF 字体不支持**（如 Linux 上常见的 Noto Sans CJK `.ttc`），会被跳过；库的 PDF 写入器只接受 `glyf` 轮廓。

找不到可用字体时，`convert` 的 Office 和 txt 输入、`watermark`、`repair` 以状态 1 结束并提示用 `-font`；OFD、PNG、JPEG 不需要字体。自动选用系统字体时命令会在标准错误打印所用路径，`-q` 关闭。

```sh
docconvert convert -notes -hidden-slides 演示.odp
docconvert convert -password-stdin 预算.ods  # 从管道读取密码
docconvert convert 报告.docx -font /path/NotoSansSC-Regular.ttf
docconvert watermark -text "内部资料" -font /path/NotoSansSC-Regular.ttf 输入.pdf 输出.pdf
```

字体文件上限为 24 MiB。因为使用系统字体，转换结果与库默认构建（内置完整字体集）可能有版式差异。

## PDF 工具

每个工具读取一个 PDF 并写入一个 PDF。输入 `-` 读取标准输入，输出 `-` 写入标准输出。输出与输入是同一个文件时命令报错。

```sh
docconvert watermark -text "内部资料" 输入.pdf 输出.pdf
docconvert scale -percent 80 输入.pdf 输出.pdf
docconvert repair 输入.pdf 输出.pdf
docconvert reverse-even -paper A4 输入.pdf 输出.pdf
docconvert watermark -text "内部资料" 输入.pdf - | docconvert scale -percent 80 - 输出.pdf
```

| 命令 | 说明 |
| --- | --- |
| `watermark -text 文本` | 平铺文字水印。`-font` 可指定水印字体，`-q` 不打印所用的系统字体 |
| `scale -percent 10..400` | 缩放页面内容并居中，页面尺寸保持不变 |
| `repair` | 修复 PDF 并补齐缺失的中文字形。`-font` 可指定回退字体 |
| `reverse-even -paper` | 提取偶数页并逆序，用于手动双面打印。页数为奇数时先补一张空白背面，纸张由 `-paper` 指定 |

## 退出码

| 退出码 | 含义 |
| --- | --- |
| 0 | 成功。可能伴随版式变化警告 |
| 1 | 转换或读写失败，原因输出到标准错误 |
| 2 | 参数错误。`docconvert <命令> -h` 查看参数 |

## 限制

- Office 文档和 JPEG 输入上限为 64 MiB，与库一致。
- 发布包用 `-tags minimal_fonts` 构建，不含库的可选字体集，可执行文件约 52 MB。
- 使用系统字体时，版式与库默认构建的回归基准可能不同。
