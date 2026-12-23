# frozen_string_literal: true

require 'json'

def lambda_handler(event:, context:) # rubocop:disable Lint/UnusedMethodArgument
  if defined?(OpenTelemetry::SDK)
    { statusCode: 200, body: "Hello #{OpenTelemetry::SDK::VERSION}" }
  else
    { statusCode: 200, body: 'Missing OpenTelemetry' }
  end
end
