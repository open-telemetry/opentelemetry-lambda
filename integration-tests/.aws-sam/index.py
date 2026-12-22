import os
import platform


def handler(event, context):
    return {
        "architecture": platform.machine(),
        "wrapper_executable": os.access("/opt/otel-handler", os.X_OK),
    }
