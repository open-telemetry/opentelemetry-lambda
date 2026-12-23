"""Sample Lambda function for HTTP and AWS SDK instrumentation."""

import os
import json
import boto3
import requests

s3 = boto3.resource("s3")


def lambda_handler(event, context):  # pylint: disable=unused-argument
    """Make an HTTP request, list S3 buckets and return the X-Ray trace ID."""
    # The sample relies on the Lambda invocation timeout.
    requests.get("http://httpbin.org/")  # pylint: disable=missing-timeout

    for bucket in s3.buckets.all():
        print(bucket.name)

    return {"statusCode": 200, "body": json.dumps(os.environ.get("_X_AMZN_TRACE_ID"))}
