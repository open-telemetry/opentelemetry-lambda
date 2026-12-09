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

const defaultInstrumentationList = ['dns', 'http', 'net'];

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

function getActiveInstrumentations(): Set<string> {
  let enabledInstrumentations: string[] = defaultInstrumentationList;
  if (process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS) {
    enabledInstrumentations =
      process.env.OTEL_NODE_ENABLED_INSTRUMENTATIONS.split(',').map(i =>
        i.trim(),
      );
  }
  const instrumentationSet = new Set<string>(enabledInstrumentations);
  if (process.env.OTEL_NODE_DISABLED_INSTRUMENTATIONS) {
    const disableInstrumentations =
      process.env.OTEL_NODE_DISABLED_INSTRUMENTATIONS.split(',').map(i =>
        i.trim(),
      );
    disableInstrumentations.forEach(di => instrumentationSet.delete(di));
  }
  return instrumentationSet;
}

async function defaultConfigureInstrumentations() {
  const instrumentations = [];
  const activeInstrumentations = getActiveInstrumentations();
  if (activeInstrumentations.has('amqplib')) {
    const { AmqplibInstrumentation } =
      await import('@opentelemetry/instrumentation-amqplib');
    instrumentations.push(new AmqplibInstrumentation());
  }
  if (activeInstrumentations.has('bunyan')) {
    const { BunyanInstrumentation } =
      await import('@opentelemetry/instrumentation-bunyan');
    instrumentations.push(new BunyanInstrumentation());
  }
  if (activeInstrumentations.has('cassandra-driver')) {
    const { CassandraDriverInstrumentation } =
      await import('@opentelemetry/instrumentation-cassandra-driver');
    instrumentations.push(new CassandraDriverInstrumentation());
  }
  if (activeInstrumentations.has('connect')) {
    const { ConnectInstrumentation } =
      await import('@opentelemetry/instrumentation-connect');
    instrumentations.push(new ConnectInstrumentation());
  }
  if (activeInstrumentations.has('dataloader')) {
    const { DataloaderInstrumentation } =
      await import('@opentelemetry/instrumentation-dataloader');
    instrumentations.push(new DataloaderInstrumentation());
  }
  if (activeInstrumentations.has('dns')) {
    const { DnsInstrumentation } =
      await import('@opentelemetry/instrumentation-dns');
    instrumentations.push(new DnsInstrumentation());
  }
  if (activeInstrumentations.has('express')) {
    const { ExpressInstrumentation } =
      await import('@opentelemetry/instrumentation-express');
    instrumentations.push(new ExpressInstrumentation());
  }
  if (activeInstrumentations.has('fs')) {
    const { FsInstrumentation } =
      await import('@opentelemetry/instrumentation-fs');
    instrumentations.push(new FsInstrumentation());
  }
  if (activeInstrumentations.has('graphql')) {
    const { GraphQLInstrumentation } =
      await import('@opentelemetry/instrumentation-graphql');
    instrumentations.push(new GraphQLInstrumentation());
  }
  if (activeInstrumentations.has('grpc')) {
    const { GrpcInstrumentation } =
      await import('@opentelemetry/instrumentation-grpc');
    instrumentations.push(new GrpcInstrumentation());
  }
  if (activeInstrumentations.has('hapi')) {
    const { HapiInstrumentation } =
      await import('@opentelemetry/instrumentation-hapi');
    instrumentations.push(new HapiInstrumentation());
  }
  if (activeInstrumentations.has('http')) {
    const { HttpInstrumentation } =
      await import('@opentelemetry/instrumentation-http');
    instrumentations.push(new HttpInstrumentation());
  }
  if (activeInstrumentations.has('ioredis')) {
    const { IORedisInstrumentation } =
      await import('@opentelemetry/instrumentation-ioredis');
    instrumentations.push(new IORedisInstrumentation());
  }
  if (activeInstrumentations.has('kafkajs')) {
    const { KafkaJsInstrumentation } =
      await import('@opentelemetry/instrumentation-kafkajs');
    instrumentations.push(new KafkaJsInstrumentation());
  }
  if (activeInstrumentations.has('knex')) {
    const { KnexInstrumentation } =
      await import('@opentelemetry/instrumentation-knex');
    instrumentations.push(new KnexInstrumentation());
  }
  if (activeInstrumentations.has('koa')) {
    const { KoaInstrumentation } =
      await import('@opentelemetry/instrumentation-koa');
    instrumentations.push(new KoaInstrumentation());
  }
  if (activeInstrumentations.has('memcached')) {
    const { MemcachedInstrumentation } =
      await import('@opentelemetry/instrumentation-memcached');
    instrumentations.push(new MemcachedInstrumentation());
  }
  if (activeInstrumentations.has('mongodb')) {
    const { MongoDBInstrumentation } =
      await import('@opentelemetry/instrumentation-mongodb');
    instrumentations.push(new MongoDBInstrumentation());
  }
  if (activeInstrumentations.has('mongoose')) {
    const { MongooseInstrumentation } =
      await import('@opentelemetry/instrumentation-mongoose');
    instrumentations.push(new MongooseInstrumentation());
  }
  if (activeInstrumentations.has('mysql')) {
    const { MySQLInstrumentation } =
      await import('@opentelemetry/instrumentation-mysql');
    instrumentations.push(new MySQLInstrumentation());
  }
  if (activeInstrumentations.has('mysql2')) {
    const { MySQL2Instrumentation } =
      await import('@opentelemetry/instrumentation-mysql2');
    instrumentations.push(new MySQL2Instrumentation());
  }
  if (activeInstrumentations.has('nestjs-core')) {
    const { NestInstrumentation } =
      await import('@opentelemetry/instrumentation-nestjs-core');
    instrumentations.push(new NestInstrumentation());
  }
  if (activeInstrumentations.has('net')) {
    const { NetInstrumentation } =
      await import('@opentelemetry/instrumentation-net');
    instrumentations.push(new NetInstrumentation());
  }
  if (activeInstrumentations.has('pg')) {
    const { PgInstrumentation } =
      await import('@opentelemetry/instrumentation-pg');
    instrumentations.push(new PgInstrumentation());
  }
  if (activeInstrumentations.has('pino')) {
    const { PinoInstrumentation } =
      await import('@opentelemetry/instrumentation-pino');
    instrumentations.push(new PinoInstrumentation());
  }
  if (activeInstrumentations.has('redis')) {
    const { RedisInstrumentation } =
      await import('@opentelemetry/instrumentation-redis');
    instrumentations.push(new RedisInstrumentation());
  }
  if (activeInstrumentations.has('restify')) {
    const { RestifyInstrumentation } =
      await import('@opentelemetry/instrumentation-restify');
    instrumentations.push(new RestifyInstrumentation());
  }
  if (activeInstrumentations.has('socket.io')) {
    const { SocketIoInstrumentation } =
      await import('@opentelemetry/instrumentation-socket.io');
    instrumentations.push(new SocketIoInstrumentation());
  }
  if (activeInstrumentations.has('undici')) {
    const { UndiciInstrumentation } =
      await import('@opentelemetry/instrumentation-undici');
    instrumentations.push(new UndiciInstrumentation());
  }
  if (activeInstrumentations.has('winston')) {
    const { WinstonInstrumentation } =
      await import('@opentelemetry/instrumentation-winston');
    instrumentations.push(new WinstonInstrumentation());
  }
  return instrumentations;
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
    if (tracerConfig.idGenerator !== undefined) {
      diag.warn(
        'configureTracer "idGenerator" option is not supported by startNodeSdk and will be ignored.',
      );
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
