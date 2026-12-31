# frozen_string_literal: true

require 'bundler'
require 'fileutils'
require 'minitest/autorun'
require 'open3'
require 'tmpdir'

# Runs the wrapper in a separate process, the way the Lambda runtime does: the wrapper is loaded
# first, then the function. The process uses the gems that are shipped in the layer.
class WrapperTest < Minitest::Test
  DISTRO = File.expand_path('..', __dir__)
  WRAPPER = File.join(DISTRO, 'lib', 'wrapper.rb')

  def test_preloads_the_libraries_of_the_function
    output, status = run_function(<<~RUBY)
      require 'set'
      puts 'function loaded'
    RUBY

    assert_predicate status, :success?, output
    assert_includes output, 'Libraries in app have been preloaded.'
    refute_includes output, 'Could not load library'
    assert_includes output, 'function loaded'
  end

  # The wrapper runs before the function has changed $LOAD_PATH, so it cannot find this library.
  def test_warns_when_a_library_cannot_be_preloaded
    output, status = run_function(<<~RUBY, 'lib/greeting.rb' => "GREETING = 'hello'\n")
      $LOAD_PATH.unshift(File.join(__dir__, 'lib'))
      require 'greeting'
      puts "function says \#{GREETING}"
    RUBY

    assert_predicate status, :success?, output
    assert_includes output, 'Could not load library greeting'
    assert_includes output, 'function says hello'
  end

  private

  def run_function(source, files = {})
    Dir.mktmpdir do |task_root|
      files.merge('app.rb' => source).each do |name, content|
        path = File.join(task_root, name)
        FileUtils.mkdir_p(File.dirname(path))
        File.write(path, content)
      end

      command = ['bundle', 'exec', 'ruby', '-r', WRAPPER, File.join(task_root, 'app.rb')]
      Bundler.with_original_env { Open3.capture2e(function_env(task_root), *command) }
    end
  end

  def function_env(task_root)
    {
      'BUNDLE_GEMFILE' => File.join(DISTRO, 'Gemfile'),
      'BUNDLE_WITHOUT' => 'development',
      'LAMBDA_TASK_ROOT' => task_root,
      'ORIG_HANDLER' => 'app.handler',
      'OTEL_TRACES_EXPORTER' => 'none'
    }
  end
end
