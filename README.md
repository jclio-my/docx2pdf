# Docx to PDF Converter (Go Version)

这是一个简单的工具，用于批量将当前目录下的 Word 文档 (`.doc`, `.docx`) 转换为 PDF。它会保持原有的子目录结构，并将结果统一输出到一个名为 `材料` 的新文件夹中。

## 目录结构示例

**运行前：**
```text
根文件夹/ (程序在此运行)
├── main.exe
├── 合同/
│   ├── 01.docx
│   └── 02.doc
└── 说明书.docx