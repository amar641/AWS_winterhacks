"""Copy new objects from the S3 intake bucket onto the Vyomanaut network.

Triggered by S3 ObjectCreated events. It reads the object, writes it to the
gateway through the S3 API, then tags the intake copy as tiered. The intake
bucket's lifecycle rule removes tiered copies after a day. Metrics go to
CloudWatch as Embedded Metric Format log lines.
"""
import json
import os
import time
import urllib.parse

import boto3
from botocore.config import Config

SRC = boto3.client("s3")
_GW = None


def gateway():
    global _GW
    if _GW is None:
        ssm = boto3.client("ssm")
        secret = ssm.get_parameter(Name=os.environ["GATEWAY_SECRET_PARAM"], WithDecryption=True)["Parameter"]["Value"]
        _GW = boto3.client(
            "s3",
            endpoint_url=os.environ["GATEWAY_URL"],
            aws_access_key_id=os.environ["GATEWAY_ACCESS_KEY"],
            aws_secret_access_key=secret,
            region_name="us-east-1",
            config=Config(s3={"addressing_style": "path"}, request_checksum_calculation="when_required",
                          response_checksum_validation="when_required", retries={"max_attempts": 3}),
        )
    return _GW


def emit(name, value, unit):
    print(json.dumps({
        "_aws": {"Timestamp": int(time.time() * 1000), "CloudWatchMetrics": [
            {"Namespace": "WinterOnMyDevice", "Dimensions": [[]], "Metrics": [{"Name": name, "Unit": unit}]}]},
        name: value}))


def handler(event, _context):
    bucket_out = os.environ["GATEWAY_BUCKET"]
    gw = gateway()
    try:
        gw.create_bucket(Bucket=bucket_out)
    except Exception:
        pass
    for rec in event.get("Records", []):
        bucket = rec["s3"]["bucket"]["name"]
        key = urllib.parse.unquote_plus(rec["s3"]["object"]["key"])
        t0 = time.time()
        try:
            body = SRC.get_object(Bucket=bucket, Key=key)["Body"].read()
            gw.put_object(Bucket=bucket_out, Key=key, Body=body)
        except Exception as exc:  # report, then let Lambda retry
            emit("TierFailed", 1, "Count")
            print(f"tier failed for {key}: {exc}")
            raise
        SRC.put_object_tagging(Bucket=bucket, Key=key, Tagging={"TagSet": [{"Key": "tiered", "Value": "true"}]})
        emit("ObjectsTiered", 1, "Count")
        emit("BytesTiered", len(body), "Bytes")
        emit("TierSeconds", round(time.time() - t0, 3), "Seconds")
    return {"ok": True}
