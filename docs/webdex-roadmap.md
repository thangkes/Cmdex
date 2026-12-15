# Webdex roadmap

[English](#english) · [Tiếng Việt](#tiếng-việt)

## English

Webdex is Cmdex's web testing window. It is built in phases; each one is tested, reviewed for security and released like any Cmdex version. Webdex never uses Cmdex's database, whatever the phase.

### Phase 1: everyday use (0.2.6, done)

- Browser and dashboard in one window (draggable split), browser detachable to its own window; sizes follow the window and Ctrl + / − / 0.
- Intercepting proxy on 127.0.0.1, in-memory certificate authority trusted only by Webdex's browser, temporary browser profile deleted on close.
- History (filters, hide static files, coloured headers, credentials marked, JSON indented), scope, Edge background traffic not recorded.
- Intercept (hold, edit, forward, drop), Repeater (tabs).
- To Cmdex: a request as a PowerShell or `curl` command pasted into the terminal; requests added to the masked log.
- Everything in memory only.

### Phase 2: analyse and keep (0.2.8, done)

- **Projects**: save the history to a file of its own, encrypted with a password if you choose; never in Cmdex's database.
- **Payloads from the Cmdex library** (the third link to Cmdex).
- **Decoder**: Base64, URL, HTML, hex, JWT decoding.
- **Comparer**: the differences between two responses.
- **Site map**: paths as a tree per host.
- **Match and replace**: change headers and bodies on the way by declared rules (never scripts).
- **Passive checks**, reading traffic only, sending nothing: cookies without security flags, missing CSP/HSTS/framing protection, permissive CORS, server versions shown, credentials in URLs, passwords over HTTP, JWT `alg: none`.
- WebSocket messages recorded; HAR export.
- **Self-signed certificates** (routers, cameras): show the fingerprint and trust that one device after you confirm.
- Larger downloads streamed instead of read whole.

### Phase 3: active testing

Only inside the declared scope, with a rate limit.

- **Intruder-lite** (done): mark positions with §…§, run a payload list, sort results by status or length; only hosts in scope, a rate limit, a confirmation before each run, stop any time.
- **Selected active checks** (done): open redirect, reflected parameters (signs of XSS), SQL errors in responses — each sends a few crafted values per parameter, in scope and rate-limited, confirmed first; findings land in the Findings tab.
- **IDOR hint** (done, passive): flags authenticated GETs that name a resource by a direct numeric id. Sends nothing — a lead to check by hand (ideally with a second account), not a confirmed flaw; shown with a "hint" badge and a clear warning.
- **Session handling**: refresh an expired token automatically.
- **Report**: findings gathered as Markdown/PDF, with weaknesses and limits stated plainly.
- **Linux**: the same features with WebKitGTK.

Ideas not yet placed: a password on the local proxy, so no other program on the computer can use it while Webdex is open.

## Tiếng Việt

Webdex là cửa sổ kiểm thử web của Cmdex. Nó được làm theo từng giai đoạn; mỗi giai đoạn đều được kiểm thử, đánh giá bảo mật và phát hành như mọi phiên bản Cmdex. Ở giai đoạn nào Webdex cũng không dùng database của Cmdex.

### Giai đoạn 1: dùng hằng ngày (0.2.6, đã xong)

- Trình duyệt và bảng điều khiển chung một cửa sổ (kéo thanh giữa), tách trình duyệt ra cửa sổ riêng được; cỡ chữ theo cửa sổ và Ctrl + / − / 0.
- Proxy chặn bắt trên 127.0.0.1, CA tạo trong bộ nhớ và chỉ trình duyệt Webdex tin, hồ sơ trình duyệt tạm xoá khi đóng.
- Lịch sử (lọc, ẩn file tĩnh, tô màu header, đánh dấu thông tin đăng nhập, thụt lề JSON), phạm vi, không ghi lưu lượng nền của Edge.
- Intercept (giữ, sửa, gửi đi, huỷ), Repeater (nhiều tab).
- Sang Cmdex: request thành lệnh PowerShell hoặc `curl` dán vào terminal; request thêm vào log đã che.
- Mọi thứ chỉ nằm trong bộ nhớ.

### Giai đoạn 2: phân tích và lưu lại (0.2.8, đã xong)

- **Dự án**: lưu lịch sử ra file riêng, mã hoá bằng mật khẩu nếu bạn chọn; không bao giờ nằm trong database Cmdex.
- **Payload từ thư viện Cmdex** (chiều nối thứ ba với Cmdex).
- **Decoder**: Base64, URL, HTML, hex, giải mã JWT.
- **Comparer**: so khác biệt giữa hai response.
- **Site map**: cây đường dẫn theo từng host.
- **Luật sửa**: tự đổi header và nội dung theo luật khai báo (không bao giờ là script).
- **Phát hiện thụ động**, chỉ đọc lưu lượng, không gửi thêm gì: cookie thiếu cờ bảo mật, thiếu CSP/HSTS/chống nhúng khung, CORS quá lỏng, lộ phiên bản server, thông tin đăng nhập trong URL, mật khẩu qua HTTP, JWT `alg: none`.
- Ghi lại tin nhắn WebSocket; xuất HAR.
- **Chứng chỉ tự ký** (router, camera): hiện dấu vân tay và tin riêng thiết bị đó sau khi bạn xác nhận.
- Tải file lớn theo dòng thay vì đọc hết một lần.

### Giai đoạn 3: kiểm thử chủ động

Chỉ trong phạm vi đã khai báo, có giới hạn tốc độ.

- **Intruder rút gọn** (đã xong): đánh dấu vị trí bằng §…§, chạy danh sách payload, xếp kết quả theo mã hoặc độ dài; chỉ host trong phạm vi, có giới hạn tốc độ, xác nhận trước mỗi lần chạy, dừng lúc nào cũng được.
- **Kiểm tra chủ động có chọn lọc** (đã xong): open redirect, tham số bị phản chiếu (dấu hiệu XSS), lỗi SQL trong response — mỗi mục gửi vài giá trị thử cho mỗi tham số, trong phạm vi và có giới hạn tốc độ, xác nhận trước; phát hiện hiện ở tab Phát hiện.
- **Dấu hiệu IDOR** (đã xong, passive): cờ các GET có xác thực gọi tài nguyên bằng ID số trực tiếp. Không gửi gì thêm — chỉ là chỗ cần tự kiểm (tốt nhất bằng tài khoản thứ hai), chưa phải lỗ hổng đã xác nhận; hiển thị kèm nhãn "dấu hiệu" và cảnh báo rõ.
- **Phiên đăng nhập**: tự làm mới token hết hạn.
- **Báo cáo**: gom phát hiện thành Markdown/PDF, ghi rõ cả điểm yếu và giới hạn.
- **Linux**: cùng tính năng, dùng WebKitGTK.

Ý tưởng chưa xếp giai đoạn: đặt mật khẩu cho proxy cục bộ, để không chương trình nào khác trên máy dùng được nó khi Webdex đang mở.
