## Cmdex 0.3.0

### English

Webdex phase 3: active testing, a report, and a first Linux browser.

- **Attack (Intruder)**: mark positions in a request with `§…§`, give a payload list, and Webdex sends the request once per payload. It sorts the answers by status or length and flags reflected payloads. In scope only, rate-limited (1–50/s), confirmed before each run and stoppable; at most 5000 requests a run.
- **Active checks**: on one request, a few crafted values per parameter look for an open redirect, a reflected value (a sign of XSS) or a database error (a sign of SQL injection). The least that shows the sign, nothing more; in scope, rate-limited, confirmed first. Findings join the Findings tab.
- **IDOR hint (passive)**: the Findings tab now flags an authenticated request that names a resource by a direct numeric id — a lead to check by hand (ideally with a second account), shown with a clear "hint" badge and warning. Nothing is sent.
- **Report**: save the findings (passive and active) as a Markdown report, grouped by kind, with a plain note of what the checks cover and do not.
- **Session handling (optional)**: when a run meets a 401, Webdex sends a login request you configured once, reads the fresh token by a pattern, sets it on a header, and retries — only to a host in scope. Declared, no scripts; the token stays in memory.
- **Linux browser (WebKitGTK)**: Webdex's browser now builds on Linux as well as Windows. It is a window of its own, its traffic through the proxy, its data ephemeral. New on Linux and not yet tested on a real Linux desktop — try it there before you rely on it.

**Security notes**: the active tests and the Intruder send requests, but only to hosts you put in Scope — checked in the engine, not just the UI — no faster than the rate you set (at most 50/s), after a confirmation that names the host and the count, and they stop when you ask. The probes send the least that shows a sign and never try to exploit. The IDOR hint and the report send nothing. The report records parameter and header names, never their secret values, and drops the query from paths. Session tokens stay in memory. On Linux the browser trusts the local proxy the same way as on Windows; nothing is added to the system's certificate store. See [SECURITY.md](https://github.com/thangkes/Cmdex/blob/main/SECURITY.md).

### Tiếng Việt

Webdex giai đoạn 3: kiểm thử chủ động, báo cáo, và trình duyệt Linux đầu tiên.

- **Tấn công (Intruder)**: đánh dấu vị trí trong request bằng `§…§`, đưa một danh sách payload, Webdex gửi request mỗi payload một lần. Nó sắp các phản hồi theo mã hoặc độ dài và cờ payload bị phản chiếu. Chỉ trong phạm vi, có giới hạn tốc độ (1–50/giây), xác nhận trước mỗi lần chạy và dừng được; tối đa 5000 request mỗi lần.
- **Kiểm tra chủ động**: trên một request, vài giá trị thử cho mỗi tham số để tìm open redirect, giá trị bị phản chiếu (dấu hiệu XSS) hoặc lỗi database (dấu hiệu SQL injection). Chỉ gửi đủ để lộ dấu hiệu, không hơn; trong phạm vi, giới hạn tốc độ, xác nhận trước. Phát hiện vào chung tab Phát hiện.
- **Dấu hiệu IDOR (thụ động)**: tab Phát hiện nay cờ một request có xác thực gọi tài nguyên bằng ID số trực tiếp — chỗ cần tự kiểm (tốt nhất bằng tài khoản thứ hai), hiển thị kèm nhãn "dấu hiệu" và cảnh báo rõ. Không gửi gì thêm.
- **Báo cáo**: lưu các phát hiện (thụ động và chủ động) thành báo cáo Markdown, nhóm theo loại, kèm ghi chú thẳng về những gì các kiểm tra có và không bao phủ.
- **Phiên đăng nhập (tuỳ chọn)**: khi một lần chạy gặp 401, Webdex gửi request đăng nhập bạn cấu hình một lần, lấy token mới theo mẫu, đặt vào một header rồi thử lại — chỉ tới host trong phạm vi. Khai báo, không script; token chỉ nằm trong bộ nhớ.
- **Trình duyệt Linux (WebKitGTK)**: trình duyệt của Webdex nay dựng được trên Linux cũng như Windows. Nó là cửa sổ riêng, lưu lượng đi qua proxy, dữ liệu ở dạng tạm. Mới có trên Linux và chưa được thử trên máy Linux thật — hãy thử ở đó trước khi tin dùng.

**Bảo mật**: kiểm thử chủ động và Intruder có gửi request, nhưng chỉ tới host bạn đưa vào Phạm vi — kiểm ở lõi, không chỉ ở giao diện — không nhanh hơn tốc độ bạn đặt (tối đa 50/giây), sau một xác nhận nêu rõ host và số lượng, và dừng được khi bạn muốn. Các probe chỉ gửi đủ để lộ dấu hiệu, không bao giờ cố khai thác. Dấu hiệu IDOR và báo cáo không gửi gì. Báo cáo ghi tên tham số và header, không bao giờ ghi giá trị bí mật của chúng, và bỏ phần query khỏi đường dẫn. Token phiên chỉ nằm trong bộ nhớ. Trên Linux, trình duyệt tin proxy cục bộ theo đúng cách như trên Windows; không có gì được thêm vào kho chứng chỉ của hệ thống. Xem [SECURITY.md](https://github.com/thangkes/Cmdex/blob/main/SECURITY.md).
