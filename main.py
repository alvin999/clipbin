import pyperclip

def convert_clipboard_to_digits():
    """
    從剪貼簿讀取內容，保留所有數字，並寫回剪貼簿。
    """
    try:
        # 1. 取得剪貼簿內容
        clipboard_content = pyperclip.paste()
        print(f"原始內容: {clipboard_content}")

        # 2. 處理內容：使用列表推導式篩選出所有數字字元
        digits_only = "".join(char for char in clipboard_content if char.isdigit())

        # 3. 將處理後的字串寫回剪貼簿
        pyperclip.copy(digits_only)
        print(f"處理後內容: {digits_only}")
        print("已將剪貼簿內容轉換為只含數字並寫回。")

    except pyperclip.PyperclipException as e:
        print(f"發生錯誤：{e}")
        print("請確認您已正確安裝所需的剪貼簿支援套件。")

# 執行程式
if __name__ == "__main__":
    convert_clipboard_to_digits()