# 第三方参考与许可

本模块的 HoYoPlay / Sophon 协议字段和处理流程参考了 [Scighost/Starward](https://github.com/Scighost/Starward)，源码参考版本为 `df8ae07b5ad4c9c6cb70d288488ce8073ce01478`。更新执行由 Go 实现，不包含 Starward 的 .NET 运行时。

Starward 的 MIT 许可声明如下，适用于参考或移植自该项目的部分：

```text
MIT License

Copyright (c) 2023 Scighost

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

Zstandard 解压使用 `github.com/klauspost/compress/zstd`；protobuf 编码解析使用项目已有的 `google.golang.org/protobuf/encoding/protowire`。其各自许可随上游 Go 模块提供，未在本目录复制依赖源码。
