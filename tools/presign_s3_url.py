#!/usr/bin/env python3
"""给 rclone serve s3 签发预签名 URL（**只用于验收**，不进产品代码）。

为什么需要：`rclone link` 只签发 GET，而 S3Presigned 适配器的 Upload 走预签名 PUT。
没有 PUT 链接，「上传这一路」就验不到。boto3 不在这台机器上，所以用标准库实现
SigV4 查询串签名（算法公开、逐字节可核对）。

**产品不自己签名**：只接受用户签好的链接，这条不变。
"""
import argparse
import datetime
import hashlib
import hmac
import urllib.parse
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402  裸 print 中文在 Windows cp1252 控制台上会崩（门禁实测抓到过）

ALGORITHM = "AWS4-HMAC-SHA256"
SERVICE = "s3"
REGION = "us-east-1"
UNSIGNED = "UNSIGNED-PAYLOAD"


def _digest(key: bytes, msg: str) -> bytes:
    return hmac.new(key, msg.encode("utf-8"), hashlib.sha256).digest()


def presign(method, endpoint, bucket, key, ak, sk, expires):
    host = urllib.parse.urlparse(endpoint).netloc
    now = datetime.datetime.now(datetime.timezone.utc)
    amz_date = now.strftime("%Y%m%dT%H%M%SZ")
    stamp = now.strftime("%Y%m%d")
    scope = stamp + "/" + REGION + "/" + SERVICE + "/aws4_request"
    uri = "/" + bucket + "/" + urllib.parse.quote(key, safe="~/~")
    params = {
        "X-Amz-Algorithm": ALGORITHM,
        "X-Amz-Credential": ak + "/" + scope,
        "X-Amz-Date": amz_date,
        "X-Amz-Expires": str(expires),
        "X-Amz-SignedHeaders": "host",
    }
    query = "&".join(
        urllib.parse.quote(k, safe="~-") + "=" + urllib.parse.quote(v, safe="~-")
        for k, v in sorted(params.items())
    )
    canonical = "\n".join([method, uri, query, "host:" + host, "", "host", UNSIGNED])
    to_sign = "\n".join([ALGORITHM, amz_date, scope, hashlib.sha256(canonical.encode("utf-8")).hexdigest()])
    k_date = _digest(("AWS4" + sk).encode("utf-8"), stamp)
    k_region = _digest(k_date, REGION)
    k_service = _digest(k_region, SERVICE)
    k_signing = _digest(k_service, "aws4_request")
    signature = hmac.new(k_signing, to_sign.encode("utf-8"), hashlib.sha256).hexdigest()
    return endpoint.rstrip("/") + uri + "?" + query + "&X-Amz-Signature=" + signature


def main():
    ap = argparse.ArgumentParser(description="签发预签名 URL（验收用）")
    ap.add_argument("--method", default="PUT", choices=["GET", "PUT"])
    ap.add_argument("--endpoint", required=True)
    ap.add_argument("--bucket", required=True)
    ap.add_argument("--key", required=True)
    ap.add_argument("--access-key", required=True)
    ap.add_argument("--secret-key", required=True)
    ap.add_argument("--expires", type=int, default=900)
    a = ap.parse_args()
    emit(presign(a.method, a.endpoint, a.bucket, a.key, a.access_key, a.secret_key, a.expires))


if __name__ == "__main__":
    main()
