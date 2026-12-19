
build-OTelLayer:
	mkdir -p $(ARTIFACTS_DIR)/python
	uv export --locked --no-dev --no-emit-project --format requirements-txt --quiet --output-file $(ARTIFACTS_DIR)/requirements.txt
	uv pip install --compile-bytecode --require-hashes --python "$$(command -v python3)" -r $(ARTIFACTS_DIR)/requirements.txt --target $(ARTIFACTS_DIR)/python
	rm $(ARTIFACTS_DIR)/requirements.txt
	uv pip freeze --python "$$(command -v python3)" --path $(ARTIFACTS_DIR)/python
	cp -r layer/* src/* $(ARTIFACTS_DIR)/python
	chmod 755 $(ARTIFACTS_DIR)/python/otel-instrument
	chmod 755 $(ARTIFACTS_DIR)/python/otel-handler
	rm -f $(ARTIFACTS_DIR)/python/.lock
	rm -rf $(ARTIFACTS_DIR)/python/boto*
	rm -rf $(ARTIFACTS_DIR)/python/urllib3*
