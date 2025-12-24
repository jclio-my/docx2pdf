package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// 配置项
const (
	OutputDirName = "材料" // 输出的总文件夹名称
	MaxConcurrency = 1     // 并发数 (LibreOffice 建议设为 1，多开容易奔溃或卡死)
)

func main() {
	// 1. 获取当前运行目录
	currentDir, err := os.Getwd()
	if err != nil {
		fmt.Printf("无法获取当前目录: %v\n", err)
		return
	}

	// 2. 确定 LibreOffice 命令
	cmdPath := getLibreOfficeCommand()
	if !checkCommand(cmdPath) {
		fmt.Println("---------------------------------------------------------")
		fmt.Printf("错误: 未找到 LibreOffice 命令: %s\n", cmdPath)
		fmt.Println("请确保已安装 LibreOffice，并将 soffice 添加到环境变量 PATH 中。")
		fmt.Println("或者修改代码中的 getLibreOfficeCommand 函数指定绝对路径。")
		fmt.Println("---------------------------------------------------------")
		if runtime.GOOS == "windows" {
			fmt.Println("按回车键退出...")
			fmt.Scanln()
		}
		return
	}

	// 3. 准备输出目录
	outputRootDir := filepath.Join(currentDir, OutputDirName)
	// 如果不存在则创建，如果存在也没关系
	_ = os.MkdirAll(outputRootDir, 0755)

	fmt.Printf("工作目录: %s\n", currentDir)
	fmt.Printf("输出目录: %s\n", outputRootDir)
	fmt.Println("开始扫描并转换...")
	fmt.Println("---------------------------------------------------------")

	// 4. 并发控制通道
	sem := make(chan struct{}, MaxConcurrency)
	var wg sync.WaitGroup

	// 5. 遍历目录
	startTime := time.Now()
	count := 0

	err = filepath.Walk(currentDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// (A)如果是目录
		if info.IsDir() {
			// 关键：跳过输出目录本身，防止死循环或污染
			if info.Name() == OutputDirName {
				return filepath.SkipDir
			}
			// 跳过隐藏目录 (如 .git)
			if strings.HasPrefix(info.Name(), ".") && info.Name() != "." {
				return filepath.SkipDir
			}
			return nil
		}

		// (B) 计算相对路径，用于保持目录结构
		relPath, err := filepath.Rel(currentDir, path)
		if err != nil {
			return nil
		}
		
		// 获取该文件所在的子文件夹 (相对于根目录)
		relDir := filepath.Dir(relPath) // 例如: "子文件夹A" 或 "."

		// 构建完整的目标文件夹路径
		targetDir := filepath.Join(outputRootDir, relDir)

		// 确保目标子文件夹存在
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			fmt.Printf("创建目录失败: %s, 错误: %v\n", targetDir, err)
			return nil
		}

		// (C) 检查文件后缀
		ext := strings.ToLower(filepath.Ext(path))
		isDocFile := ext == ".doc" || ext == ".docx"

		// 忽略 Word 临时文件 (~$开头)
		if strings.HasPrefix(filepath.Base(path), "~$") {
			return nil
		}

		// 如果不是文档文件，直接复制到输出目录
		if !isDocFile {
			targetFile := filepath.Join(targetDir, filepath.Base(path))
			// 检查目标文件是否已存在
			if _, err := os.Stat(targetFile); err == nil {
				fmt.Printf("[跳过] 已存在: %s\n", relPath)
				return nil
			}
			// 复制文件
			if err := copyFile(path, targetFile); err != nil {
				fmt.Printf("X [复制失败] %s: %v\n", relPath, err)
			} else {
				fmt.Printf("[复制] %s\n", relPath)
			}
			return nil
		}

		// (D) 检查目标 PDF 是否已存在
		fileNameNoExt := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		targetPdfPath := filepath.Join(targetDir, fileNameNoExt+".pdf")

		if _, err := os.Stat(targetPdfPath); err == nil {
			fmt.Printf("[跳过] 已存在: %s\n", relPath)
			return nil
		}

		// (E) 执行转换
		count++
		wg.Add(1)
		
		// 这里的协程用于并发控制，但转换本身通常建议串行
		go func(srcFile, dstDir, relName string) {
			defer wg.Done()
			sem <- struct{}{}        // 获取锁
			defer func() { <-sem }() // 释放锁

			fmt.Printf("[转换中] %s ...\n", relName)
			err := convertToPdf(cmdPath, srcFile, dstDir)
			if err != nil {
				fmt.Printf("X [失败] %s: %v\n", relName, err)
			} else {
				// 简单的成功提示，保持控制台整洁
			}
		}(path, targetDir, relPath)

		return nil
	})

	wg.Wait()
	duration := time.Since(startTime)

	fmt.Println("---------------------------------------------------------")
	fmt.Printf("处理完成! 共尝试转换 %d 个文件，耗时: %v\n", count, duration)
	fmt.Printf("结果保存在: %s\n", outputRootDir)
	
	if runtime.GOOS == "windows" {
		fmt.Println("按回车键退出...")
		fmt.Scanln()
	}
}

// 调用命令行转换
func convertToPdf(cmdStr, inputFile, outputDir string) error {
	// 命令格式: soffice --headless --convert-to pdf "input.docx" --outdir "output/dir"
	args := []string{
		"--headless",
		"--convert-to", "pdf",
		inputFile,
		"--outdir", outputDir,
	}

	cmd := exec.Command(cmdStr, args...)
	// 捕获输出以防调试需要，但在生产中通常忽略标准输出
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v, Log: %s", err, string(output))
	}
	return nil
}

// 获取 LibreOffice 命令路径
func getLibreOfficeCommand() string {
	switch runtime.GOOS {
	case "windows":
		// 优先尝试 PATH 中的命令
		if checkCommand("soffice") {
			return "soffice"
		}
		// 常见的 Windows 安装路径备选
		paths := []string{
			`C:\Program Files\LibreOffice\program\soffice.exe`,
			`C:\Program Files (x86)\LibreOffice\program\soffice.exe`,
		}
		for _, p := range paths {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		return "soffice" // 默认回退
	case "darwin": // macOS
		return "/Applications/LibreOffice.app/Contents/MacOS/soffice"
	default: // Linux
		return "libreoffice" // 或者是 "soffice"
	}
}

// 检查命令是否存在
func checkCommand(cmd string) bool {
	// 如果是绝对路径，检查文件是否存在
	if filepath.IsAbs(cmd) {
		_, err := os.Stat(cmd)
		return err == nil
	}
	// 如果是命令名，检查 PATH
	_, err := exec.LookPath(cmd)
	// macOS 的 LookPath 即使安装了可能也找不到，暂时放宽
	if runtime.GOOS == "darwin" {
		return true
	}
	return err == nil
}

// 复制文件
func copyFile(src, dst string) error {
	// 打开源文件
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	// 获取源文件信息
	sourceInfo, err := sourceFile.Stat()
	if err != nil {
		return err
	}

	// 创建目标文件
	destFile, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, sourceInfo.Mode())
	if err != nil {
		return err
	}
	defer destFile.Close()

	// 复制文件内容
	_, err = io.Copy(destFile, sourceFile)
	return err
}