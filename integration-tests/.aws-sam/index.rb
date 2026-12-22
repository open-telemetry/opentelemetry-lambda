require "etc"

def handler(event:, context:)
  {
    architecture: Etc.uname[:machine],
    wrapper_executable: File.executable?("/opt/otel-handler"),
  }
end
