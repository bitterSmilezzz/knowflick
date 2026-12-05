package syncback_test

// S3 预签名适配器在**真实 S3 兼容服务**上的验证（E1 的另一条腿）。
//
// 为什么值得单独做：该适配器的注释写着「本仓本机没有 S3/MinIO 端点，手写 SigV4 无从复算」，
// 所以它的测试一直用的是 httptest 替身——验的是「我们对预签名的理解」，
// 不是「真实 S3 服务怎么响应」。rclone serve s3 提供了这个外部锚点：它会真的校验 SigV4。
//
// **能验**：真实签发的预签名 URL 能否被适配器读通；没登记的对象是否给 ErrNotFound；
//   过期/无效链接是否给出可操作的错误。
// **Upload**：工具链里没有 boto3，所以 tools/presign_s3_url.py 用标准库实现 SigV4 查询串签名，
//   给 rclone serve s3 签发真实的预签名 PUT（实测被接受：PUT 200 且文件真的落盘）。
//   这样「上传这一路」也有真实锚点，而不是只有替身。
//
// 用法：tools/verify_s3_presigned.sh（它起 rclone serve s3、签发链接、注入环境变量）

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/syncback"
)

func TestS3PresignedAgainstRealServer(t *testing.T) {
	goodURL := os.Getenv("KF_S3_E2E_GOOD_URL")
	missingURL := os.Getenv("KF_S3_E2E_OTHER_URL")
	if goodURL == "" || !strings.Contains(goodURL, "X-Amz-Signature") {
		t.Skip("需要 tools/verify_s3_presigned.sh 提供的真实预签名 URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	shards := map[string]string{"note-a": goodURL}
	if missingURL != "" {
		shards["note-b"] = missingURL
	}
	adapter := syncback.S3Presigned{ObjectURLs: shards}

	// 1. 列举：预签名模式不做增量，只把登记清单给出去。这条在真实服务上同样成立。
	page, err := adapter.List(ctx, "")
	if err != nil {
		t.Fatalf("列举失败：%v", err)
	}
	if len(page.Objects) != len(shards) {
		t.Fatalf("列举应返回登记的 %d 项，实际 %d", len(shards), len(page.Objects))
	}

	// 2. 下载：真实服务端会校验签名，能拿到字节才算通。
	data, err := adapter.Download(ctx, syncback.ObjectRef{Name: "note-a"})
	if err != nil {
		t.Fatalf("从真实 S3 下载失败（签名可能被拒）：%v", err)
	}
	if len(data) == 0 {
		t.Fatal("下载到空内容")
	}
	t.Logf("真实 S3 下载成功：%d 字节", len(data))

	// 3. 没登记的对象：正常业务态，不是故障。
	_, err = adapter.Download(ctx, syncback.ObjectRef{Name: "never-registered"})
	if !errors.Is(err, syncback.ErrNotFound) {
		t.Fatalf("没登记的对象应返回 ErrNotFound，实际：%v", err)
	}

	// 4. 被篡改的链接：真实服务端会 403，适配器必须给「重新签发」这种可操作的提示，
	//    而不是只报一个状态码。
	broken := goodURL[:len(goodURL)-1] + "0"
	if broken == goodURL {
		broken = goodURL + "0"
	}
	brokenAdapter := syncback.S3Presigned{ObjectURLs: map[string]string{"note-bad": broken}}
	_, err = brokenAdapter.Download(ctx, syncback.ObjectRef{Name: "note-bad"})
	if err == nil {
		t.Fatal("被篡改的预签名链接必须失败")
	}
	if !strings.Contains(err.Error(), "预签名") {
		t.Fatalf("错误应说明是预签名链接的问题，实际：%v", err)
	}
	t.Logf("篡改链接被拒且错误可操作：%v", err)

	// 5. 上传：用**真实签发的预签名 PUT**（tools/presign_s3_url.py 用标准库签的 SigV4），
	//    再读回来核对内容——这才证明 Upload 这一路对真实 S3 也成立。
	putURL := os.Getenv("KF_S3_E2E_PUT_URL")
	if putURL == "" {
		t.Log("未提供预签名 PUT 链接，上传这一路本机仍无锚点")
		return
	}
	payload := []byte("kf-s3-upload-payload")
	upAdapter := syncback.S3Presigned{ObjectURLs: map[string]string{"note-up": putURL}}
	if err := upAdapter.Upload(ctx, syncback.ObjectRef{Name: "note-up"}, payload); err != nil {
		t.Fatalf("用真实预签名 PUT 上传失败：%v", err)
	}
	// 读回：另取一条读链接，内容必须是刚传上去的。
	if readURL := os.Getenv("KF_S3_E2E_PUT_READ_URL"); readURL != "" {
		back, err := syncback.S3Presigned{ObjectURLs: map[string]string{"note-up": readURL}}.
			Download(ctx, syncback.ObjectRef{Name: "note-up"})
		if err != nil {
			t.Fatalf("读回刚上传的对象失败：%v", err)
		}
		if string(back) != string(payload) {
			t.Fatalf("读回内容不符：%q", string(back))
		}
		t.Logf("真实预签名 PUT 上传并读回成功：%d 字节", len(back))
	}
}
