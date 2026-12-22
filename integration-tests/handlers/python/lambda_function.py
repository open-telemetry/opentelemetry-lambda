import json
import os
import platform

import boto3

sts = boto3.client("sts")


def lambda_handler(event, context):
    if isinstance(event, dict) and event.get("smoke_test") is True:
        return {
            "architecture": platform.machine(),
            "wrapper_executable": os.access("/opt/otel-handler", os.X_OK),
        }

    identity = sts.get_caller_identity()
    return {
        "statusCode": 200,
        "body": json.dumps({"status": "ok", "account": identity["Account"]}),
    }
