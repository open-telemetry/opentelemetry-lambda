
build-OTelLayer:
	mkdir -p $(ARTIFACTS_DIR)/ruby/gems/3.3.0
	bundle config set --global silence_root_warning 1
	bundle config set --local path 'ruby'
	bundle config set --local without 'development'
	bundle install
	cp -r ruby/ruby/3.3.0/* $(ARTIFACTS_DIR)/ruby/gems/3.3.0
	cp layer/otel-handler $(ARTIFACTS_DIR)/otel-handler
	cp lib/wrapper.rb $(ARTIFACTS_DIR)/wrapper.rb
	rm -rf $(ARTIFACTS_DIR)/ruby/gems/3.3.0/cache
