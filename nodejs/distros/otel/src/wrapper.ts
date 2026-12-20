import {
  context,
  ContextManager,
  diag,
  DiagConsoleLogger,
  logs,
  metrics,
  propagation,
  TextMapPropagator,
  trace,
} from '@opentelemetry/api';
import {
  CompositePropagator,
  diagLogLevelFromString,
  getBooleanFromEnv,
  getStringFromEnv,
} from '@opentelemetry/core';
import { getPropagator } from '@opentelemetry/auto-configuration-propagators';
import {
  NodeSDK,
  startNodeSdk,
  type NodeSDKConfiguration,
  type StartSdkFromConfigOptions,
  type StartSdkFromEnvOptions,
} from '@opentelemetry/sdk-node';
import type { TracerProviderOptions } from '@opentelemetry/sdk-trace';
import {
  processDetector,
  resourceAttributesEnvDetector,
  serviceNameEnvDetector,
} from '@opentelemetry/resources';
import { awsLambdaDetector } from '@opentelemetry/resource-detector-aws';
import {
  Instrumentation,
  registerInstrumentations,
} from '@opentelemetry/instrumentation';
import {
  AwsInstrumentation,
  AwsSdkInstrumentationConfig,
} from '@opentelemetry/instrumentation-aws-sdk';
import {
  AwsLambdaInstrumentation,
  AwsLambdaInstrumentationConfig,
} from '@opentelemetry/instrumentation-aws-lambda';
import { defaultConfigureInstrumentations } from './instrumentations';

export interface SDKRegistrationConfig {
  propagator?: TextMapPropagator | null;
  contextManager?: ContextManager | null;
}

// Instrumentations are left out: startNodeSdk registers them before it sets up
// the providers, so the layer registers its own after startNodeSdk() instead.
export type SdkConfig = Omit<StartSdkFromEnvOptions, 'instrumentations'> &
  Omit<StartSdkFromConfigOptions, 'configFile' | 'instrumentations'>;

declare global {
  // In case of downstream configuring span processors etc
  function configureLambdaInstrumentation(
    config: AwsLambdaInstrumentationConfig,
  ): AwsLambdaInstrumentationConfig;
  function configureAwsInstrumentation(
    defaultConfig: AwsSdkInstrumentationConfig,
  ): AwsSdkInstrumentationConfig;
  function configureInstrumentations(): Instrumentation[];

  // Gets the Lambda defaults before the deprecated hooks below update them.
  function configureSdk(defaultConfig: SdkConfig): SdkConfig;

  /** @deprecated Use configureSdk. */
  function configureTracer(
    defaultConfig: TracerProviderOptions,
  ): TracerProviderOptions;
  /** @deprecated Use configureSdk. */
  function configureSdkRegistration(
    defaultSdkRegistration: SDKRegistrationConfig,
  ): SDKRegistrationConfig;

  // No explicit metric type here, but "unknown" type.
  // Because metric packages are important dynamically.
  /** @deprecated Use configureSdk. */
  function configureMeter(defaultConfig: unknown): unknown;

  // No explicit logger type here, but "unknown" type.
  // Because logger packages are important dynamically.
  /** @deprecated Use configureSdk. */
  function configureLogger(defaultConfig: unknown): unknown;
}

async function createInstrumentations() {
  return [
    new AwsInstrumentation(
      typeof configureAwsInstrumentation === 'function'
        ? configureAwsInstrumentation({ suppressInternalInstrumentation: true })
        : { suppressInternalInstrumentation: true },
    ),
    new AwsLambdaInstrumentation(
      typeof configureLambdaInstrumentation === 'function'
        ? configureLambdaInstrumentation({})
        : {},
    ),
    ...(typeof configureInstrumentations === 'function'
      ? configureInstrumentations()
      : await defaultConfigureInstrumentations()),
  ];
}

async function initializeSdk() {
  // Read while the layer logger is active so invalid propagator warnings show.
  let sdkConfig: SdkConfig = {
    resourceDetectors: [
      awsLambdaDetector,
      resourceAttributesEnvDetector,
      serviceNameEnvDetector,
      processDetector,
    ],
    propagators: [getPropagator()],
  };
  if (typeof configureSdk === 'function') {
    sdkConfig = configureSdk(sdkConfig);
  }

  // Deprecated hooks update the SDK options only when defined.
  if (typeof configureTracer === 'function') {
    const tracerConfig = configureTracer({
      resource: sdkConfig.baseResource,
      sampler: sdkConfig.sampler,
      spanLimits: sdkConfig.spanLimits,
      idGenerator: sdkConfig.idGenerator,
      spanProcessors: sdkConfig.spanProcessors ?? [],
    });
    if (Object.hasOwn(tracerConfig, 'resource')) {
      sdkConfig.baseResource = tracerConfig.resource;
    }
    if (Object.hasOwn(tracerConfig, 'sampler')) {
      sdkConfig.sampler = tracerConfig.sampler;
    }
    if (Object.hasOwn(tracerConfig, 'spanLimits')) {
      sdkConfig.spanLimits = tracerConfig.spanLimits;
    }
    if (Object.hasOwn(tracerConfig, 'idGenerator')) {
      sdkConfig.idGenerator = tracerConfig.idGenerator;
    }
    if (Object.hasOwn(tracerConfig, 'spanProcessors')) {
      sdkConfig.spanProcessors =
        sdkConfig.spanProcessors === undefined
          ? nonEmpty(tracerConfig.spanProcessors)
          : tracerConfig.spanProcessors;
    }
  }

  // Only readers and views are supported from the deprecated meter hook.
  if (typeof configureMeter === 'function') {
    const readers = sdkConfig.metricReaders ?? [];
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const meterConfig: any =
      configureMeter({
        readers,
        views: sdkConfig.views,
      }) ?? {};
    if (Object.hasOwn(meterConfig, 'readers')) {
      sdkConfig.metricReaders =
        sdkConfig.metricReaders === undefined && meterConfig.readers === readers
          ? nonEmpty(meterConfig.readers)
          : meterConfig.readers;
    }
    if (Object.hasOwn(meterConfig, 'views')) {
      sdkConfig.views = meterConfig.views;
    }
  }

  // Only processors are supported from the deprecated logger hook.
  if (typeof configureLogger === 'function') {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const loggerConfig: any =
      configureLogger({
        processors: sdkConfig.logRecordProcessors ?? [],
      }) ?? {};
    if (Object.hasOwn(loggerConfig, 'processors')) {
      sdkConfig.logRecordProcessors =
        sdkConfig.logRecordProcessors === undefined
          ? nonEmpty(loggerConfig.processors)
          : loggerConfig.processors;
    }
  }

  let legacySdkConfig: Partial<NodeSDKConfiguration> = {};
  if (typeof configureSdkRegistration === 'function') {
    let currentPropagator = toSinglePropagator(sdkConfig.propagators);
    const sdkRegistrationConfig = configureSdkRegistration({
      propagator: currentPropagator,
    });
    if (Object.hasOwn(sdkRegistrationConfig, 'propagator')) {
      currentPropagator = sdkRegistrationConfig.propagator ?? currentPropagator;
    }
    if (Object.hasOwn(sdkRegistrationConfig, 'contextManager')) {
      // NodeSDK treats null as "leave the context manager unset", as register() did.
      legacySdkConfig = {
        resource: sdkConfig.baseResource,
        resourceDetectors: sdkConfig.resourceDetectors ?? undefined,
        autoDetectResources: true,
        sampler: sdkConfig.sampler,
        spanLimits: sdkConfig.spanLimits,
        idGenerator: sdkConfig.idGenerator,
        spanProcessors: sdkConfig.spanProcessors,
        metricReaders: sdkConfig.metricReaders,
        logRecordProcessors: sdkConfig.logRecordProcessors,
        views: sdkConfig.views,
        contextManager: sdkRegistrationConfig.contextManager as ContextManager,
        textMapPropagator: currentPropagator,
      };
    } else {
      sdkConfig.propagators = currentPropagator ? [currentPropagator] : [];
    }
  }

  if (Object.keys(legacySdkConfig).length > 0) {
    if (getStringFromEnv('OTEL_LOG_LEVEL') != null) {
      diag.disable();
    }
    const sdk = new NodeSDK(legacySdkConfig);
    sdk.start();
  } else {
    // startNodeSdk installs its own diag logger when the SDK is enabled or
    // configured via OTEL_CONFIG_FILE. Drop ours first so it does not warn
    // about the override.
    if (
      getStringFromEnv('OTEL_CONFIG_FILE') != null ||
      !getBooleanFromEnv('OTEL_SDK_DISABLED')
    ) {
      diag.disable();
    }
    startNodeSdk(sdkConfig);
  }

  // Create instrumentations if they have not been created before
  // to prevent additional coldstart overhead
  // caused by creations and initializations of instrumentations.
  if (!instrumentations || !instrumentations.length) {
    instrumentations = await createInstrumentations();
  }

  // Register the instrumentations again now that startNodeSdk has set the
  // global providers. They are not passed to startNodeSdk: startNodeSdkFromEnv
  // registers them before it creates the providers, so the Lambda
  // instrumentation would bind the no-op tracer provider and never flush at
  // the end of an invocation.
  disableInstrumentations = registerInstrumentations({ instrumentations });
}

function toSinglePropagator(
  propagators: TextMapPropagator[] | undefined,
): TextMapPropagator | undefined {
  if (!propagators || propagators.length === 0) {
    return undefined;
  }
  if (propagators.length === 1) {
    return propagators[0];
  }
  return new CompositePropagator({ propagators });
}

function nonEmpty<T>(list: T[] | undefined): T[] | undefined {
  return list && list.length ? list : undefined;
}

export async function wrap() {
  if (!initialized) {
    throw new Error('Not initialized yet');
  }

  await initializeSdk();
}

export async function unwrap() {
  if (!initialized) {
    throw new Error('Not initialized yet');
  }

  if (disableInstrumentations) {
    disableInstrumentations();
    disableInstrumentations = () => {};
  }
  instrumentations = [];

  context.disable();
  propagation.disable();
  trace.disable();
  metrics.disable();
  logs.disable();
}

export async function init() {
  if (initialized) {
    return;
  }

  instrumentations = await createInstrumentations();

  // Register instrumentations synchronously to ensure code is patched even before provider is ready.
  disableInstrumentations = registerInstrumentations({
    instrumentations,
  });

  initialized = true;
}

export function logDebug(message: string, ...args: unknown[]) {
  diag.debug(message, ...args);
}

let initialized = false;
let instrumentations: Instrumentation[];
let disableInstrumentations: () => void;

// Configure lambda logging
const logLevel = diagLogLevelFromString(getStringFromEnv('OTEL_LOG_LEVEL'));
diag.setLogger(new DiagConsoleLogger(), logLevel);
