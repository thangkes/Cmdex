## Cmdex 0.3.1

### English

A new **Filter a file** window.

- **Filter a file** (in the menu, on Windows and Linux) opens a window where you drop a text file — a config, a log — and see it next to a masked copy, masked the same way as the terminal log (passwords, keys, IP and MAC addresses, serial numbers, user and host names, and your own rules).
- Turn kinds of values on or off for this file only, and select text in the original to **mask this too**.
- **Save masked file** writes the masked copy to a new name (`config.txt` → `config.masked.txt`); **Copy masked** puts it on the clipboard.

**Security notes**: the window never opens the database and has no key to it. The file you drop stays in that window, in memory, and is forgotten when it closes — it is never written anywhere or sent anywhere. Only the masked copy is written, and only to the file you choose (0600). Category toggles and "mask this too" are temporary and do not change your masked-log settings. The left panel shows the original with its real secrets, so do not share your screen while it is visible. Only text files are accepted (up to 8 MiB); masking by patterns is never complete, so read the masked copy before you share it. See [SECURITY.md](https://github.com/thangkes/Cmdex/blob/main/SECURITY.md).

### Tiếng Việt

Thêm cửa sổ **Lọc file**.

- **Lọc file** (trên menu, chạy được trên Windows và Linux) mở một cửa sổ để bạn kéo một file văn bản — file cấu hình, file log — vào và xem nó cạnh bản đã che, che đúng cách như log terminal (mật khẩu, khoá, địa chỉ IP và MAC, số serial, tên người dùng và tên máy, cùng luật của bạn).
- Bật/tắt từng loại giá trị chỉ cho riêng file này, và bôi đen chữ trong bản gốc để **che cả cái này**.
- **Lưu file đã che** ghi bản đã che theo tên mới (`config.txt` → `config.masked.txt`); **Copy bản đã che** đưa nó vào clipboard.

**Bảo mật**: cửa sổ này không bao giờ mở database và không giữ khoá vào database. File bạn kéo vào chỉ nằm trong cửa sổ đó, trong bộ nhớ, và bị quên khi đóng — không bao giờ được ghi ra đâu hay gửi đi đâu. Chỉ bản đã che được ghi ra, và chỉ ghi vào đúng file bạn chọn (0600). Việc bật/tắt loại và "che cả cái này" chỉ là tạm thời, không đổi cấu hình log đã che của bạn. Khung bên trái hiện bản gốc với bí mật thật, nên đừng chia sẻ màn hình khi nó đang hiện. Chỉ nhận file văn bản (tối đa 8 MiB); che theo mẫu không bao giờ đủ 100%, nên hãy đọc lại bản đã che trước khi chia sẻ. Xem [SECURITY.md](https://github.com/thangkes/Cmdex/blob/main/SECURITY.md).
