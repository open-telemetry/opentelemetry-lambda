# frozen_string_literal: true

require 'aws-sdk-core'
require 'etc'
require 'json'

def handler(event:, context:) # rubocop:disable Lint/UnusedMethodArgument
  if event.is_a?(Hash) && event['smoke_test'] == true
    return {
      architecture: Etc.uname[:machine],
      wrapper_executable: File.executable?('/opt/otel-handler')
    }
  end

  identity = Aws::STS::Client.new.get_caller_identity
  { statusCode: 200, body: JSON.generate({ status: 'ok', account: identity.account }) }
end
