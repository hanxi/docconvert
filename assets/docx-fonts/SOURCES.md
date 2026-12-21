# Office fallback fonts

The TrueType files are distributed with their SIL Open Font License notices.

- [Carlito](https://github.com/google/fonts/tree/main/ofl/carlito) · [license](Carlito/OFL.txt)
- [Caladea](https://github.com/google/fonts/tree/main/ofl/caladea) · [license](Caladea/OFL.txt)
- [Noto Sans SC](https://github.com/hanxi/cups-web/blob/3cc4c1f0888e67ca7dac2e238ae8eda57dd06909/cmd/server/assets/fonts/NotoSansSC.ttf) · [license](NotoSansSC/OFL.txt)

The bold CJK face is a static weight 700 instance of the variable font linked above. It keeps the same 30,890 Unicode mappings as the application's regular face. The browser requests the compressed file only when a bold run needs it. To reproduce it, use the linked source file, FontTools 4.65.0 and gzip.

# Office 替代字体

TrueType 字体文件随附 SIL 开源字体许可。字体来源和许可链接见上方。

中文粗体由上方链接中的 Noto Sans SC 可变字体在字重 700 生成，保留与应用常规字重相同的 30,890 个 Unicode 字符映射。浏览器只在需要粗体回退时请求压缩文件。使用链接中的原始字体、FontTools 4.65.0 和 gzip 可复现该文件。

```sh
SOURCE_DATE_EPOCH=1797874576 python3 -m fontTools.varLib.instancer NotoSansSC.ttf wght=700 --update-name-table --output Bold.ttf
gzip -n -9 -c Bold.ttf > Bold.ttf.gz
```
