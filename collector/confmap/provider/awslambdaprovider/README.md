# AWS Lambda configuration provider

Use `${awslambda:extensionAPI}` to read the AWS account ID returned when the
extension registered with the Lambda Extensions API. For example, add this
statement to a transform processor in a traces pipeline:

```yaml
processors:
  transform:
    trace_statements:
      - 'set(resource.attributes["cloud.account.id"], "${awslambda:extensionAPI}")'
```

The provider reuses the registration result when the Collector reloads its
configuration. The account ID remains a string, including any leading zeros.
If the runtime omits the account ID, configurations referencing it fail to
resolve. Other configurations are unaffected.
