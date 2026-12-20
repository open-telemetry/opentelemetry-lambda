import assert from 'assert';
import { defaultConfigureInstrumentations } from '../src/instrumentations';

describe('defaultConfigureInstrumentations', () => {
  let oldEnv: NodeJS.ProcessEnv;

  beforeEach(() => {
    oldEnv = { ...process.env };
    delete process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS;
    delete process.env.OTEL_NODE_DISABLED_INSTRUMENTATIONS;
  });

  afterEach(() => {
    process.env = oldEnv;
  });

  async function loadedNames(): Promise<string[]> {
    const instrumentations = await defaultConfigureInstrumentations();
    // Instrumentations patch modules when created, so turn them off again.
    instrumentations.forEach(instrumentation => instrumentation.disable());
    return instrumentations.map(instrumentation => {
      return instrumentation.instrumentationName.replace(
        '@opentelemetry/instrumentation-',
        '',
      );
    });
  }

  it('loads dns, http and net by default', async () => {
    assert.deepStrictEqual(await loadedNames(), ['dns', 'http', 'net']);
  });

  it('loads only the instrumentations in OTEL_NODE_ENABLED_INSTRUMENTATIONS', async () => {
    process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS = 'undici,http';
    assert.deepStrictEqual(await loadedNames(), ['http', 'undici']);
  });

  it('ignores whitespace around names in the lists', async () => {
    process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS = ' http , undici ';
    assert.deepStrictEqual(await loadedNames(), ['http', 'undici']);
  });

  it('removes OTEL_NODE_DISABLED_INSTRUMENTATIONS from the defaults', async () => {
    process.env.OTEL_NODE_DISABLED_INSTRUMENTATIONS = 'net';
    assert.deepStrictEqual(await loadedNames(), ['dns', 'http']);
  });

  it('applies the disabled list after the enabled list', async () => {
    process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS = 'http,undici';
    process.env.OTEL_NODE_DISABLED_INSTRUMENTATIONS = 'http';
    assert.deepStrictEqual(await loadedNames(), ['undici']);
  });

  it('ignores names that are not known instrumentations', async () => {
    process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS = 'http,not-a-real-one';
    assert.deepStrictEqual(await loadedNames(), ['http']);
  });

  it('loads nothing when only unknown names are enabled', async () => {
    process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS = 'not-a-real-one';
    assert.deepStrictEqual(await loadedNames(), []);
  });
});
