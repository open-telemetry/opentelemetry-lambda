using Amazon.Lambda.APIGatewayEvents;
using Amazon.Lambda.Core;
using Amazon.S3;
using OpenTelemetry;
using OpenTelemetry.Instrumentation.AWSLambda;
using OpenTelemetry.Trace;
using System;
using System.Text.Json.Serialization;

// Assembly attribute to enable the Lambda function's JSON input to be converted into a .NET class.
[assembly: LambdaSerializer(typeof(Amazon.Lambda.Serialization.SystemTextJson.DefaultLambdaJsonSerializer))]

namespace AwsSdkSample
{
    public sealed class SampleRequest : APIGatewayHttpApiV2ProxyRequest
    {
        [JsonPropertyName("smoke_test")]
        public bool SmokeTest { get; set; }
    }

    public class Function
    {
        public static TracerProvider tracerProvider;

        static Function()
        {
            AppContext.SetSwitch("System.Net.Http.SocketsHttpHandler.Http2UnencryptedSupport", true);

            tracerProvider = Sdk.CreateTracerProviderBuilder()
                .AddAWSInstrumentation()
                .AddOtlpExporter()
                .AddAWSLambdaConfigurations()
                .Build();
        }

        // use AwsSdkSample::AwsSdkSample.Function::TracingFunctionHandler as input Lambda handler instead
        public APIGatewayHttpApiV2ProxyResponse TracingFunctionHandler(SampleRequest request, ILambdaContext context)
        {
            return AWSLambdaWrapper.Trace(tracerProvider, FunctionHandler, request, context);
        }

        /// <summary>
        /// A simple function that takes a function URL request and returns a function URL response
        /// </summary>
        /// <param name="input"></param>
        /// <param name="context"></param>
        /// <returns></returns>
        public APIGatewayHttpApiV2ProxyResponse FunctionHandler(APIGatewayHttpApiV2ProxyRequest request, ILambdaContext context)
        {
            // The SAM smoke job invokes the handler without AWS credentials.
            var localSmokeTest = request is SampleRequest { SmokeTest: true }
                && Environment.GetEnvironmentVariable("AWS_SAM_LOCAL") == "true";
            if (!localSmokeTest)
            {
                using var s3Client = new AmazonS3Client();
                _ = s3Client.ListBucketsAsync().Result;
            }

            return new APIGatewayHttpApiV2ProxyResponse() { StatusCode = 200, Body = "Hello Validator!" };
        }
    }
}
