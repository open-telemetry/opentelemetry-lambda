
build-OTelLayer:
	mkdir -p $(ARTIFACTS_DIR)/python
	uv pip install --compile-bytecode --python "$$(command -v python3)" -r requirements.txt -t $(ARTIFACTS_DIR)/python
	uv pip freeze --python "$$(command -v python3)" --path $(ARTIFACTS_DIR)/python
	cp -r layer/* src/* $(ARTIFACTS_DIR)/python
	chmod 755 $(ARTIFACTS_DIR)/python/otel-instrument
	chmod 755 $(ARTIFACTS_DIR)/python/otel-handler
	rm -f $(ARTIFACTS_DIR)/python/.lock
	rm -rf $(ARTIFACTS_DIR)/python/boto*
	rm -rf $(ARTIFACTS_DIR)/python/urllib3*
