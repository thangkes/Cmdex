## Cmdex 0.3.3

### English

**Filter a file**: paste text, and faster custom masking.

- **Paste a log, not only a file.** The window now has a box next to the drop zone: paste a log or any text and filter it the same way. Use whichever you like — dropping a file or pasting text — and the other is hidden.
- **"Mask this too" is now instant.** Adding a custom string no longer re-scans the whole file through every pattern. The category/rule masking is done once and reused, and only the extra strings are replaced — hundreds of times faster on a large file, with the same result.

Frontend and the window's own masking only; isolation and what is written are unchanged (the window never opens the database, the original stays in memory and is never written, only the masked copy is saved; pasted text is checked and capped the same way as a file).

### Tiếng Việt

**Lọc file**: dán văn bản, và che thủ công nhanh hơn.

- **Dán log, không chỉ file.** Cửa sổ nay có một ô cạnh vùng kéo file: dán log hay bất kỳ văn bản nào rồi lọc y như với file. Dùng cách nào tuỳ bạn — kéo file hoặc dán text — và cách kia sẽ ẩn đi.
- **"Che cả cái này" nay tức thì.** Thêm một chuỗi che thủ công không còn quét lại toàn bộ file qua mọi mẫu nữa. Phần che theo loại/luật được làm một lần rồi tái dùng, chỉ thay các chuỗi thêm — nhanh hơn hàng trăm lần với file lớn, kết quả vẫn như cũ.

Chỉ thay đổi giao diện và phần che của riêng cửa sổ; sự cô lập và những gì được ghi ra vẫn như cũ (cửa sổ không bao giờ mở database, bản gốc chỉ nằm trong bộ nhớ và không bao giờ được ghi ra, chỉ bản đã che được lưu; văn bản dán cũng được kiểm và giới hạn như một file).
