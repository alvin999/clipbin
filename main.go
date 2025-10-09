package main

import (
	"fmt"
	"regexp"

	"golang.design/x/clipboard"
)

func main() {
	// 步驟 1: 檢查剪貼簿是否可用 (使用新的 clipboard.Init() 檢查方式)
	err := clipboard.Init()
	if err != nil {
		fmt.Printf("剪貼簿功能無法使用或初始化失敗: %v\n", err)
		return
	}

	// 步驟 2: 讀取剪貼簿內容
	data := clipboard.Read(clipboard.FmtText)
	if len(data) == 0 {
		fmt.Println("剪貼簿中沒有文字內容。")
		return
	}

	originalString := string(data)
	fmt.Printf("原始字串：%s\n", originalString)

	// 步驟 3: 使用正規表達式移除所有非數字的字元
	// [^0-9] 代表任何不是數字的字元
	reg := regexp.MustCompile(`[^0-9]`)
	cleanedString := reg.ReplaceAllString(originalString, "")

	// 步驟 4: 將處理後的字串寫回剪貼簿
	clipboard.Write(clipboard.FmtText, []byte(cleanedString))

	fmt.Printf("處理後字串：%s\n", cleanedString)
	fmt.Println("已將處理後的字串寫回剪貼簿。")
}
