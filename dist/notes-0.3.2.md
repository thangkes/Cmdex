## Cmdex 0.3.2

### English

Improvements to the **Filter a file** window.

- **Masked parts stand out.** The masked copy now highlights what was masked (`IP-1`, `••••••`, `HOST-2`…), the same way as the shared log window, so it is easy to see where a value was hidden instead of hunting through plain text.
- **Clear button.** A **Clear** button empties the window so you can drop a different file cleanly; dropping a new file also resets the previous one on its own.
- **Right-click to copy or mask.** Select text in either panel — the original or the masked copy — and right-click for **Copy** or **Mask this too**. Masking hides that exact text everywhere, in this file only.

Frontend only; the masking engine, the isolation and what is written are unchanged from 0.3.1 (the window still never opens the database, the original stays in memory and is never written, only the masked copy is saved). Highlighted parts are drawn as plain text, never as markup, so file content cannot inject anything.

### Tiếng Việt

Cải tiến cho cửa sổ **Lọc file**.

- **Làm nổi phần đã che.** Bản đã che nay tô nổi những chỗ đã che (`IP-1`, `••••••`, `HOST-2`…), giống như cửa sổ log chia sẻ, để dễ thấy chỗ nào đã bị ẩn thay vì phải dò trong chữ thường.
- **Nút Xóa.** Nút **Xóa** dọn sạch cửa sổ để bạn kéo một file khác vào gọn gàng; kéo file mới cũng tự reset file cũ.
- **Chuột phải để copy hoặc che.** Bôi đen chữ ở một trong hai khung — bản gốc hoặc bản đã che — rồi chuột phải để chọn **Copy** hoặc **Che cả cái này**. Che sẽ ẩn đúng đoạn đó ở mọi nơi, chỉ trong file này.

Chỉ thay đổi giao diện; bộ che, sự cô lập và những gì được ghi ra vẫn như 0.3.1 (cửa sổ vẫn không bao giờ mở database, bản gốc chỉ nằm trong bộ nhớ và không bao giờ được ghi ra, chỉ bản đã che được lưu). Phần tô nổi được vẽ bằng chữ thường, không bao giờ là mã, nên nội dung file không thể tiêm gì vào.
