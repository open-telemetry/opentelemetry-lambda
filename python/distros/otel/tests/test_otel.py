# Copyright The OpenTelemetry Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""
This file tests that the `otel-handler` script included in this repository
successfully instruments OTel Python in a mock Lambda environment.
"""

import fileinput
import json
import os
import subprocess
import sys
from importlib import import_module, reload
from shutil import which
from types import SimpleNamespace
from unittest import mock
from opentelemetry import propagate
from opentelemetry.environment_variables import OTEL_PROPAGATORS
from opentelemetry.instrumentation.aws_lambda import (
    _HANDLER,
    _X_AMZN_TRACE_ID,
    ORIG_HANDLER,
    AwsLambdaInstrumentor,
)
from opentelemetry.propagators.aws.aws_xray_propagator import (
    TRACE_ID_FIRST_PART_LENGTH,
    TRACE_ID_VERSION,
)
from opentelemetry.sdk.environment_variables import (
    OTEL_EXPERIMENTAL_RESOURCE_DETECTORS,
    OTEL_RESOURCE_ATTRIBUTES,
)
from opentelemetry.semconv._incubating.attributes.cloud_attributes import (
    CLOUD_PLATFORM,
    CLOUD_PROVIDER,
    CLOUD_REGION,
    CLOUD_RESOURCE_ID,
)
from opentelemetry.semconv._incubating.attributes.faas_attributes import (
    FAAS_INSTANCE,
    FAAS_INVOCATION_ID,
    FAAS_MAX_MEMORY,
    FAAS_NAME,
    FAAS_VERSION,
)
from opentelemetry.test.test_base import TestBase
from opentelemetry.trace import SpanKind

AWS_LAMBDA_EXEC_WRAPPER = "AWS_LAMBDA_EXEC_WRAPPER"
AWS_LAMBDA_FUNCTION_NAME = "AWS_LAMBDA_FUNCTION_NAME"
AWS_LAMBDA_FUNCTION_VERSION = "AWS_LAMBDA_FUNCTION_VERSION"
AWS_LAMBDA_LOG_STREAM_NAME = "AWS_LAMBDA_LOG_STREAM_NAME"
AWS_LAMBDA_FUNCTION_MEMORY_SIZE = "AWS_LAMBDA_FUNCTION_MEMORY_SIZE"
AWS_REGION = "AWS_REGION"
INIT_OTEL_SCRIPTS_DIR = os.path.join(
    *(os.path.dirname(__file__), "..", "layer")
)
OTEL_WRAPPER_DIR = os.path.join(*(os.path.dirname(__file__), "..", "src"))
TOX_PYTHON_DIRECTORY = os.path.dirname(os.path.dirname(which("python3")))

MOCK_AWS_REGION = "us-west-2"
MOCK_AWS_LAMBDA_FUNCTION_VERSION = "$LATEST"
MOCK_AWS_LAMBDA_LOG_STREAM_NAME = "2024/01/01/[$LATEST]abcdef0123456789"
MOCK_AWS_LAMBDA_FUNCTION_MEMORY_SIZE = "128"

MOCK_LAMBDA_CONTEXT = SimpleNamespace(
    aws_request_id="mock_aws_request_id",
    invoked_function_arn="arn:aws:lambda:us-west-2:123456789012:function:my-function",
    function_name="my-function",
)

MOCK_XRAY_TRACE_ID = 0x5FB7331105E8BB83207FA31D4D9CDB4C
MOCK_XRAY_TRACE_ID_STR = f"{MOCK_XRAY_TRACE_ID:x}"
MOCK_XRAY_PARENT_SPAN_ID = 0x3328B8445A6DBAD2
MOCK_XRAY_TRACE_CONTEXT_COMMON = (
    f"Root={TRACE_ID_VERSION}-{MOCK_XRAY_TRACE_ID_STR[:TRACE_ID_FIRST_PART_LENGTH]}-"
    f"{MOCK_XRAY_TRACE_ID_STR[TRACE_ID_FIRST_PART_LENGTH:]};Parent={MOCK_XRAY_PARENT_SPAN_ID:x}"
)
MOCK_XRAY_TRACE_CONTEXT_SAMPLED = f"{MOCK_XRAY_TRACE_CONTEXT_COMMON};Sampled=1"
MOCK_XRAY_TRACE_CONTEXT_NOT_SAMPLED = (
    f"{MOCK_XRAY_TRACE_CONTEXT_COMMON};Sampled=0"
)

# See more:
# https://www.w3.org/TR/trace-context/#examples-of-http-traceparent-headers

MOCK_W3C_TRACE_ID = 0x5CE0E9A56015FEC5AADFA328AE398115
MOCK_W3C_PARENT_SPAN_ID = 0xAB54A98CEB1F0AD2
MOCK_W3C_TRACE_CONTEXT_SAMPLED = (
    f"00-{MOCK_W3C_TRACE_ID:x}-{MOCK_W3C_PARENT_SPAN_ID:x}-01"
)

MOCK_W3C_TRACE_STATE_KEY = "vendor_specific_key"
MOCK_W3C_TRACE_STATE_VALUE = "test_value"


def replace_in_file(filename, old_text, new_text):
    """Replace text in a layer script in place."""
    with fileinput.FileInput(filename, inplace=True) as file_object:
        for line in file_object:
            # This directs the output to the file, not the console
            print(line.replace(old_text, new_text), end="")


OTEL_HANDLER_ENV_MARKER = "OTEL_HANDLER_ENV:"


def get_otel_handler_env(*env_names):
    """Runs `otel-handler` and returns the named environment variables it sets."""
    print_env_program = (
        "import json, os;"
        f"print('{OTEL_HANDLER_ENV_MARKER}' + json.dumps("
        f"{{name: os.environ.get(name) for name in {env_names!r}}}"
        "))"
    )

    completed_subprocess = subprocess.run(
        [
            os.path.join(INIT_OTEL_SCRIPTS_DIR, "otel-handler"),
            "python3",
            "-c",
            print_env_program,
        ],
        check=True,
        stdout=subprocess.PIPE,
        text=True,
    )

    for line in completed_subprocess.stdout.splitlines():
        if line.startswith(OTEL_HANDLER_ENV_MARKER):
            return json.loads(line[len(OTEL_HANDLER_ENV_MARKER) :])

    raise AssertionError("otel-handler did not report its environment")


def mock_aws_lambda_exec_wrapper():
    """Mocks automatically instrumenting user Lambda function by pointing
    `AWS_LAMBDA_EXEC_WRAPPER` to the `otel-handler` script.

    TODO: It would be better if `moto`'s `mock_lambda` supported setting
    AWS_LAMBDA_EXEC_WRAPPER so we could make the call to Lambda instead.

    See more:
    https://aws-otel.github.io/docs/getting-started/lambda/lambda-python
    """

    # NOTE: Because we run as a subprocess, the python packages are NOT patched
    # with instrumentation. In this test we just make sure we can complete auto
    # instrumentation without error and the correct environment variabels are
    # set. A future improvement might have us run `opentelemetry-instrument` in
    # this process to imitate `otel-handler`, but our lambda handler does not
    # call other instrumented libraries so we have no use for it for now.

    print_environ_program = (
        "import os;"
        f"print(f\"{ORIG_HANDLER}={{os.environ['{ORIG_HANDLER}']}}\");"
        f"print(f\"{_HANDLER}={{os.environ['{_HANDLER}']}}\");"
    )

    completed_subprocess = subprocess.run(
        [
            os.path.join(INIT_OTEL_SCRIPTS_DIR, "otel-handler"),
            "python3",
            "-c",
            print_environ_program,
        ],
        check=True,
        stdout=subprocess.PIPE,
        text=True,
    )

    # NOTE: Because `otel-handler` cannot affect this python environment, we
    # parse the stdout produced by our test python program to update the
    # environment in this parent python process.

    for env_var_line in completed_subprocess.stdout.split("\n"):
        if env_var_line:
            env_key, env_value = env_var_line.split("=")
            os.environ[env_key] = env_value


def mock_execute_lambda(event=None):
    """Mocks the AWS Lambda execution. Mocks importing and then calling the
    method at the current `_HANDLER` environment variable. Like the real Lambda,
    if `AWS_LAMBDA_EXEC_WRAPPER` is defined, it executes that before `_HANDLER`.

    NOTE: We don't use `moto`'s `mock_lambda` because we are not instrumenting
    calls to AWS Lambda using the AWS SDK. Instead, we are instrumenting AWS
    Lambda itself.

    See more:
    https://docs.aws.amazon.com/lambda/latest/dg/runtimes-modify.html#runtime-wrapper

    Args:
        event: The Lambda event which may or may not be used by instrumentation.
    """
    AwsLambdaInstrumentor().instrument()

    # The point of the repo is to test using the script, so we can count on it
    # being here for every test and do not check for its existence.
    # if os.environ[AWS_LAMBDA_EXEC_WRAPPER]:
    globals()[os.environ[AWS_LAMBDA_EXEC_WRAPPER]]()

    module_name, handler_name = os.environ[_HANDLER].rsplit(".", 1)
    handler_module = import_module(module_name.replace("/", "."))
    getattr(handler_module, handler_name)(event, MOCK_LAMBDA_CONTEXT)


class TestAwsLambdaInstrumentor(TestBase):
    """AWS Lambda Instrumentation Testsuite"""

    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        sys.path.append(OTEL_WRAPPER_DIR)
        replace_in_file(
            os.path.join(INIT_OTEL_SCRIPTS_DIR, "otel-handler"),
            'export LAMBDA_LAYER_PKGS_DIR="/opt/python"',
            f'export LAMBDA_LAYER_PKGS_DIR="{TOX_PYTHON_DIRECTORY}"',
        )
        replace_in_file(
            os.path.join(INIT_OTEL_SCRIPTS_DIR, "otel-instrument"),
            'export LAMBDA_LAYER_PKGS_DIR="/opt/python"',
            f'export LAMBDA_LAYER_PKGS_DIR="{TOX_PYTHON_DIRECTORY}"',
        )

    def setUp(self):
        self.common_env_patch = mock.patch.dict(
            "os.environ",
            {
                AWS_LAMBDA_EXEC_WRAPPER: "mock_aws_lambda_exec_wrapper",
                AWS_LAMBDA_FUNCTION_NAME: "my-function",
                AWS_LAMBDA_FUNCTION_VERSION: MOCK_AWS_LAMBDA_FUNCTION_VERSION,
                AWS_LAMBDA_LOG_STREAM_NAME: MOCK_AWS_LAMBDA_LOG_STREAM_NAME,
                AWS_LAMBDA_FUNCTION_MEMORY_SIZE: MOCK_AWS_LAMBDA_FUNCTION_MEMORY_SIZE,
                AWS_REGION: MOCK_AWS_REGION,
                OTEL_EXPERIMENTAL_RESOURCE_DETECTORS: "aws_lambda",
                _HANDLER: "mocks.lambda_function.handler",
            },
        )
        self.common_env_patch.start()
        super().setUp()

    def tearDown(self):
        super().tearDown()
        self.common_env_patch.stop()
        AwsLambdaInstrumentor().uninstrument()

    @classmethod
    def tearDownClass(cls):
        super().tearDownClass()
        sys.path.remove(OTEL_WRAPPER_DIR)
        replace_in_file(
            os.path.join(INIT_OTEL_SCRIPTS_DIR, "otel-handler"),
            f'export LAMBDA_LAYER_PKGS_DIR="{TOX_PYTHON_DIRECTORY}"',
            'export LAMBDA_LAYER_PKGS_DIR="/opt/python"',
        )
        replace_in_file(
            os.path.join(INIT_OTEL_SCRIPTS_DIR, "otel-instrument"),
            f'export LAMBDA_LAYER_PKGS_DIR="{TOX_PYTHON_DIRECTORY}"',
            'export LAMBDA_LAYER_PKGS_DIR="/opt/python"',
        )

    def test_lambda_resource_detector_configured(self):
        """The wrapper enables the Lambda detector without hardcoding its attributes."""
        with mock.patch.dict(
            "os.environ",
            {
                OTEL_EXPERIMENTAL_RESOURCE_DETECTORS: "",
                OTEL_RESOURCE_ATTRIBUTES: "",
            },
        ):
            env = get_otel_handler_env(
                OTEL_EXPERIMENTAL_RESOURCE_DETECTORS,
                OTEL_RESOURCE_ATTRIBUTES,
            )

        self.assertEqual(
            env[OTEL_EXPERIMENTAL_RESOURCE_DETECTORS], "aws_lambda"
        )
        # Lambda attributes come from the resource detector now, not from
        # OTEL_RESOURCE_ATTRIBUTES.
        resource_attributes = env[OTEL_RESOURCE_ATTRIBUTES] or ""
        for lambda_attribute in (
            "cloud.platform=",
            "cloud.provider=",
            "cloud.region=",
            "faas.instance=",
            "faas.name=",
            "faas.version=",
        ):
            self.assertNotIn(lambda_attribute, resource_attributes)

    def test_lambda_resource_detector_preserves_user_detectors(self):
        """The wrapper keeps user-configured detectors after the Lambda detector."""
        with mock.patch.dict(
            "os.environ",
            {
                OTEL_EXPERIMENTAL_RESOURCE_DETECTORS: "aws_ec2",
            },
        ):
            env = get_otel_handler_env(OTEL_EXPERIMENTAL_RESOURCE_DETECTORS)

        self.assertEqual(
            env[OTEL_EXPERIMENTAL_RESOURCE_DETECTORS], "aws_lambda,aws_ec2"
        )

    def test_active_tracing(self):
        """Active tracing uses the X-Ray parent and Lambda resource attributes."""
        test_env_patch = mock.patch.dict(
            "os.environ",
            {
                **os.environ,
                # Using Active tracing
                _X_AMZN_TRACE_ID: MOCK_XRAY_TRACE_CONTEXT_SAMPLED,
                OTEL_PROPAGATORS: "xray-lambda"
            },
        )
        test_env_patch.start()

        # try to load propagators based on the OTEL_PROPAGATORS env var
        reload(propagate)

        mock_execute_lambda()

        spans = self.memory_exporter.get_finished_spans()

        assert spans

        self.assertEqual(len(spans), 1)
        span = spans[0]
        self.assertEqual(span.name, MOCK_LAMBDA_CONTEXT.function_name)
        self.assertEqual(span.get_span_context().trace_id, MOCK_XRAY_TRACE_ID)
        self.assertEqual(span.kind, SpanKind.SERVER)
        self.assertSpanHasAttributes(
            span,
            {
                CLOUD_RESOURCE_ID: MOCK_LAMBDA_CONTEXT.invoked_function_arn,
                FAAS_INVOCATION_ID: MOCK_LAMBDA_CONTEXT.aws_request_id,
            },
        )

        resource_atts = span.resource.attributes
        self.assertEqual(resource_atts[CLOUD_PLATFORM], "aws_lambda")
        self.assertEqual(resource_atts[CLOUD_PROVIDER], "aws")
        self.assertEqual(resource_atts[CLOUD_REGION], MOCK_AWS_REGION)
        self.assertEqual(
            resource_atts[FAAS_NAME], os.environ[AWS_LAMBDA_FUNCTION_NAME]
        )
        self.assertEqual(
            resource_atts[FAAS_VERSION],
            os.environ[AWS_LAMBDA_FUNCTION_VERSION],
        )
        self.assertEqual(
            resource_atts[FAAS_INSTANCE],
            os.environ[AWS_LAMBDA_LOG_STREAM_NAME],
        )
        self.assertEqual(
            resource_atts[FAAS_MAX_MEMORY],
            int(os.environ[AWS_LAMBDA_FUNCTION_MEMORY_SIZE]),
        )

        parent_context = span.parent
        self.assertEqual(
            parent_context.trace_id, span.get_span_context().trace_id
        )
        self.assertEqual(parent_context.span_id, MOCK_XRAY_PARENT_SPAN_ID)
        self.assertTrue(parent_context.is_remote)

        test_env_patch.stop()

    def test_parent_context_from_lambda_event(self):
        """The tracecontext propagator reads the W3C parent from event headers."""
        test_env_patch = mock.patch.dict(
            "os.environ",
            {
                **os.environ,
                # NOT Active Tracing
                _X_AMZN_TRACE_ID: MOCK_XRAY_TRACE_CONTEXT_NOT_SAMPLED,
                # NOT using the X-Ray Propagator
                OTEL_PROPAGATORS: "tracecontext",
            },
        )
        test_env_patch.start()

        # try to load propagators based on the OTEL_PROPAGATORS env var
        reload(propagate)

        mock_execute_lambda(
            {
                "headers": {
                    "traceparent": MOCK_W3C_TRACE_CONTEXT_SAMPLED,
                    "tracestate": (
                        f"{MOCK_W3C_TRACE_STATE_KEY}={MOCK_W3C_TRACE_STATE_VALUE},foo=1,bar=2"
                    ),
                }
            }
        )

        spans = self.memory_exporter.get_finished_spans()

        assert spans

        self.assertEqual(len(spans), 1)
        span = spans[0]
        self.assertEqual(span.get_span_context().trace_id, MOCK_W3C_TRACE_ID)

        parent_context = span.parent
        self.assertEqual(
            parent_context.trace_id, span.get_span_context().trace_id
        )
        self.assertEqual(parent_context.span_id, MOCK_W3C_PARENT_SPAN_ID)
        self.assertEqual(len(parent_context.trace_state), 3)
        self.assertEqual(
            parent_context.trace_state.get(MOCK_W3C_TRACE_STATE_KEY),
            MOCK_W3C_TRACE_STATE_VALUE,
        )
        self.assertTrue(parent_context.is_remote)

        test_env_patch.stop()
