using Amazon.Lambda.Serialization.Json;
using AwsSdkSample;

public class FunctionTests
{
    [Fact]
    public void LocalSmokeRequestReturnsSuccessWithoutCallingS3()
    {
        using var input = new MemoryStream("""{"smoke_test":true}"""u8.ToArray());
        var request = new JsonSerializer().Deserialize<SampleRequest>(input);
        Assert.True(request.SmokeTest);

        var previous = Environment.GetEnvironmentVariable("AWS_SAM_LOCAL");
        try
        {
            Environment.SetEnvironmentVariable("AWS_SAM_LOCAL", "true");
            var response = new Function().FunctionHandler(request, null);
            Assert.Equal(200, response.StatusCode);
            Assert.Equal("Hello Validator!", response.Body);
        }
        finally
        {
            Environment.SetEnvironmentVariable("AWS_SAM_LOCAL", previous);
        }
    }
}
