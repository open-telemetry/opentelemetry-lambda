# frozen_string_literal: true

require 'opentelemetry-sdk'
require 'opentelemetry-exporter-otlp'
require 'opentelemetry-instrumentation-anthropic'
require 'opentelemetry-instrumentation-active_support'
require 'opentelemetry-instrumentation-action_pack'
require 'opentelemetry-instrumentation-active_job'
require 'opentelemetry-instrumentation-active_record'
require 'opentelemetry-instrumentation-action_view'
require 'opentelemetry-instrumentation-action_mailer'
require 'opentelemetry-instrumentation-active_storage'
require 'opentelemetry-instrumentation-aws_sdk'
require 'opentelemetry-instrumentation-aws_lambda'
require 'opentelemetry-instrumentation-bunny'
require 'opentelemetry-instrumentation-lmdb'
require 'opentelemetry-instrumentation-http'
require 'opentelemetry-instrumentation-httpx'
require 'opentelemetry-instrumentation-koala'
require 'opentelemetry-instrumentation-active_model_serializers'
require 'opentelemetry-instrumentation-concurrent_ruby'
require 'opentelemetry-instrumentation-dalli'
require 'opentelemetry-instrumentation-delayed_job'
require 'opentelemetry-instrumentation-ethon'
require 'opentelemetry-instrumentation-excon'
require 'opentelemetry-instrumentation-faraday'
require 'opentelemetry-instrumentation-grape'
require 'opentelemetry-instrumentation-graphql'
require 'opentelemetry-instrumentation-grpc'
require 'opentelemetry-instrumentation-gruf'
require 'opentelemetry-instrumentation-http_client'
require 'opentelemetry-instrumentation-mongo'
require 'opentelemetry-instrumentation-mysql2'
require 'opentelemetry-instrumentation-openai'
require 'opentelemetry-instrumentation-pg'
require 'opentelemetry-instrumentation-que'
require 'opentelemetry-instrumentation-racecar'
require 'opentelemetry-instrumentation-rack'
require 'opentelemetry-instrumentation-rails'
require 'opentelemetry-instrumentation-rake'
require 'opentelemetry-instrumentation-rdkafka'
require 'opentelemetry-instrumentation-redis'
require 'opentelemetry-instrumentation-restclient'
require 'opentelemetry-instrumentation-resque'
require 'opentelemetry-instrumentation-ruby_kafka'
require 'opentelemetry-instrumentation-sidekiq'
require 'opentelemetry-instrumentation-sinatra'
require 'opentelemetry-instrumentation-trilogy'
require 'opentelemetry/resource/detector'

# We need to load the function code's dependencies, and _before_ any dependencies might
# be initialized outside of the function handler, bootstrap instrumentation.
def preload_function_dependencies # rubocop:disable Metrics/AbcSize, Metrics/MethodLength
  default_task_location = ENV.fetch('LAMBDA_TASK_ROOT', '/var/task')

  handler_file = ENV.values_at('ORIG_HANDLER', '_HANDLER').compact.first&.split('.')&.first

  unless handler_file && File.exist?("#{default_task_location}/#{handler_file}.rb")
    OpenTelemetry.logger.warn { 'Could not find the original handler file to preload libraries.' }
    return nil
  end

  libraries = File.read("#{default_task_location}/#{handler_file}.rb")
                  .scan(/^\s*require\s+['"]([^'"]+)['"]/)
                  .flatten

  libraries.each do |lib|
    require lib
  rescue LoadError, StandardError => e
    OpenTelemetry.logger.warn { "Could not load library #{lib}: #{e.message}" }
  end
  handler_file
end

handler_file = preload_function_dependencies

OpenTelemetry.logger.info { "Libraries in #{handler_file} have been preloaded." } if handler_file

OpenTelemetry::SDK.configure do |c|
  lambda_resource = OpenTelemetry::Resource::Detector::AWS.detect([:lambda])
  c.resource = lambda_resource.merge(OpenTelemetry::SDK::Resources::Resource.default)
  c.use_all
end

def otel_wrapper(event:, context:)
  otel_wrapper = OpenTelemetry::Instrumentation::AwsLambda::Handler.new
  otel_wrapper.call_wrapped(event: event, context: context)
end
