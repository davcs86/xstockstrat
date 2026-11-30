import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientReadableStream, type ClientUnaryCall, type handleServerStreamingCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
export declare const protobufPackage = "xstockstrat.notify.v1";
export declare enum AlertSeverity {
    ALERT_SEVERITY_UNSPECIFIED = "ALERT_SEVERITY_UNSPECIFIED",
    ALERT_SEVERITY_INFO = "ALERT_SEVERITY_INFO",
    ALERT_SEVERITY_WARNING = "ALERT_SEVERITY_WARNING",
    ALERT_SEVERITY_ERROR = "ALERT_SEVERITY_ERROR",
    ALERT_SEVERITY_CRITICAL = "ALERT_SEVERITY_CRITICAL",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function alertSeverityFromJSON(object: any): AlertSeverity;
export declare function alertSeverityToJSON(object: AlertSeverity): string;
export declare function alertSeverityToNumber(object: AlertSeverity): number;
export interface Alert {
    alertId: string;
    severity: AlertSeverity;
    /** e.g. "trade", "risk", "system", "indicator" */
    category: string;
    title: string;
    body: string;
    sourceService: string;
    /** empty = broadcast */
    targetUserId: string;
    createdAt?: Date | undefined;
    /** arbitrary structured context */
    context?: {
        [key: string]: any;
    } | undefined;
    tags: string[];
    acknowledged: boolean;
    correlationId: string;
    /**
     * Per-user read state (feature 203). Populated for the calling user on ListAlerts via a LEFT JOIN
     * on notify.alert_reads; StreamAlerts leaves read=false (proto3 default). read_at is absent when unread.
     */
    read: boolean;
    readAt?: Date | undefined;
}
export interface EmitAlertRequest {
    severity: AlertSeverity;
    category: string;
    title: string;
    body: string;
    sourceService: string;
    targetUserId: string;
    context?: {
        [key: string]: any;
    } | undefined;
    tags: string[];
    correlationId: string;
}
export interface EmitAlertResponse {
    alertId: string;
    createdAt?: Date | undefined;
}
export interface StreamAlertsRequest {
    /**
     * DEPRECATED: ignored; the owner is resolved from the x-user-id header.
     *
     * @deprecated
     */
    userId: string;
    /** filter by category; empty = all */
    categories: string[];
    /** filter by severity; empty = all */
    severities: AlertSeverity[];
    includeAcknowledged: boolean;
}
export interface AcknowledgeAlertRequest {
    alertId: string;
    /**
     * DEPRECATED: ignored; the owner is resolved from the x-user-id header.
     *
     * @deprecated
     */
    userId: string;
}
export interface AcknowledgeAlertResponse {
    success: boolean;
}
export interface ListAlertsRequest {
    /**
     * DEPRECATED: ignored; the owner is resolved from the x-user-id header.
     *
     * @deprecated
     */
    userId: string;
    categories: string[];
    limit: number;
    pageToken: string;
    /** feature 203 — when true, return only alerts the calling user has not read */
    unreadOnly: boolean;
}
export interface ListAlertsResponse {
    alerts: Alert[];
    nextPageToken: string;
    /** feature 203 — count of the calling user's unread alerts */
    unreadCount: number;
}
export interface MarkAlertReadRequest {
    /** Owner resolved from the propagated x-user-id header (C-03), never the body. */
    alertIds: string[];
}
export interface MarkAlertReadResponse {
}
export interface GetAlertRequest {
    /** Owner resolved from the propagated x-user-id header (C-03), never the body. */
    alertId: string;
}
/** Web Push subscription registration (feature 165 — pwa-notifications). */
export interface RegisterPushSubscriptionRequest {
    /**
     * No user_id field — the owner is resolved from the propagated x-user-id metadata header (C-03),
     * never trusted from the request body.
     */
    endpoint: string;
    /** client public key (PushSubscription.keys.p256dh) */
    p256dh: string;
    /** client auth secret (PushSubscription.keys.auth) */
    auth: string;
    /** optional device label for debugging */
    userAgent: string;
}
export interface RegisterPushSubscriptionResponse {
    subscriptionId: string;
}
export interface UnregisterPushSubscriptionRequest {
    /** delete by endpoint only — no user_id (an endpoint is a possession-proven capability) */
    endpoint: string;
}
export interface UnregisterPushSubscriptionResponse {
    deleted: boolean;
}
export interface FanoutWebhookRequest {
    callbackUrl: string;
    eventName: string;
    payload?: {
        [key: string]: any;
    } | undefined;
    idempotencyKey: string;
    validateOnly: boolean;
}
export interface FanoutWebhookResponse {
}
export declare const Alert: MessageFns<Alert>;
export declare const EmitAlertRequest: MessageFns<EmitAlertRequest>;
export declare const EmitAlertResponse: MessageFns<EmitAlertResponse>;
export declare const StreamAlertsRequest: MessageFns<StreamAlertsRequest>;
export declare const AcknowledgeAlertRequest: MessageFns<AcknowledgeAlertRequest>;
export declare const AcknowledgeAlertResponse: MessageFns<AcknowledgeAlertResponse>;
export declare const ListAlertsRequest: MessageFns<ListAlertsRequest>;
export declare const ListAlertsResponse: MessageFns<ListAlertsResponse>;
export declare const MarkAlertReadRequest: MessageFns<MarkAlertReadRequest>;
export declare const MarkAlertReadResponse: MessageFns<MarkAlertReadResponse>;
export declare const GetAlertRequest: MessageFns<GetAlertRequest>;
export declare const RegisterPushSubscriptionRequest: MessageFns<RegisterPushSubscriptionRequest>;
export declare const RegisterPushSubscriptionResponse: MessageFns<RegisterPushSubscriptionResponse>;
export declare const UnregisterPushSubscriptionRequest: MessageFns<UnregisterPushSubscriptionRequest>;
export declare const UnregisterPushSubscriptionResponse: MessageFns<UnregisterPushSubscriptionResponse>;
export declare const FanoutWebhookRequest: MessageFns<FanoutWebhookRequest>;
export declare const FanoutWebhookResponse: MessageFns<FanoutWebhookResponse>;
/**
 * NotifyService — gRPC server-streaming alert delivery.
 * Services emit alerts via EmitAlert; subscribers receive via StreamAlerts.
 */
export type NotifyServiceService = typeof NotifyServiceService;
export declare const NotifyServiceService: {
    /** Emit an alert from any service */
    readonly emitAlert: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/EmitAlert";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: EmitAlertRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => EmitAlertRequest;
        readonly responseSerialize: (value: EmitAlertResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => EmitAlertResponse;
    };
    /**
     * Server-streaming: subscribe to alerts matching filters
     * Server pushes alerts as they arrive — connection is long-lived
     */
    readonly streamAlerts: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/StreamAlerts";
        readonly requestStream: false;
        readonly responseStream: true;
        readonly requestSerialize: (value: StreamAlertsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => StreamAlertsRequest;
        readonly responseSerialize: (value: Alert) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Alert;
    };
    /** Acknowledge receipt of alert */
    readonly acknowledgeAlert: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/AcknowledgeAlert";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: AcknowledgeAlertRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => AcknowledgeAlertRequest;
        readonly responseSerialize: (value: AcknowledgeAlertResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => AcknowledgeAlertResponse;
    };
    /** List historical alerts */
    readonly listAlerts: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/ListAlerts";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListAlertsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListAlertsRequest;
        readonly responseSerialize: (value: ListAlertsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListAlertsResponse;
    };
    /**
     * Mark one or more alerts read for the calling user (feature 203). Owner resolved from the
     * propagated x-user-id header (C-03). Idempotent — re-marking preserves the original read_at.
     */
    readonly markAlertRead: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/MarkAlertRead";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: MarkAlertReadRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => MarkAlertReadRequest;
        readonly responseSerialize: (value: MarkAlertReadResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => MarkAlertReadResponse;
    };
    /**
     * Get one alert visible to the calling user (targeted at them, or broadcast). Owner resolved from
     * the propagated x-user-id header (C-03). NOT_FOUND for a missing, not-visible or malformed id.
     */
    readonly getAlert: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/GetAlert";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetAlertRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetAlertRequest;
        readonly responseSerialize: (value: Alert) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Alert;
    };
    /**
     * Register (or upsert) a Web Push subscription for the calling user.
     * The owner is resolved from the propagated x-user-id metadata header (C-03), never the body.
     */
    readonly registerPushSubscription: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/RegisterPushSubscription";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: RegisterPushSubscriptionRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => RegisterPushSubscriptionRequest;
        readonly responseSerialize: (value: RegisterPushSubscriptionResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => RegisterPushSubscriptionResponse;
    };
    /** Remove a Web Push subscription by its endpoint (the browser proves possession via getSubscription()). */
    readonly unregisterPushSubscription: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/UnregisterPushSubscription";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: UnregisterPushSubscriptionRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => UnregisterPushSubscriptionRequest;
        readonly responseSerialize: (value: UnregisterPushSubscriptionResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => UnregisterPushSubscriptionResponse;
    };
    /**
     * Accept an event for at-least-once HTTPS delivery to callback_url. Internal callers only
     * (mTLS peer SAN). validate_only checks the URL and stores nothing.
     */
    readonly fanoutWebhook: {
        readonly path: "/xstockstrat.notify.v1.NotifyService/FanoutWebhook";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: FanoutWebhookRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => FanoutWebhookRequest;
        readonly responseSerialize: (value: FanoutWebhookResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => FanoutWebhookResponse;
    };
};
export interface NotifyServiceServer extends UntypedServiceImplementation {
    /** Emit an alert from any service */
    emitAlert: handleUnaryCall<EmitAlertRequest, EmitAlertResponse>;
    /**
     * Server-streaming: subscribe to alerts matching filters
     * Server pushes alerts as they arrive — connection is long-lived
     */
    streamAlerts: handleServerStreamingCall<StreamAlertsRequest, Alert>;
    /** Acknowledge receipt of alert */
    acknowledgeAlert: handleUnaryCall<AcknowledgeAlertRequest, AcknowledgeAlertResponse>;
    /** List historical alerts */
    listAlerts: handleUnaryCall<ListAlertsRequest, ListAlertsResponse>;
    /**
     * Mark one or more alerts read for the calling user (feature 203). Owner resolved from the
     * propagated x-user-id header (C-03). Idempotent — re-marking preserves the original read_at.
     */
    markAlertRead: handleUnaryCall<MarkAlertReadRequest, MarkAlertReadResponse>;
    /**
     * Get one alert visible to the calling user (targeted at them, or broadcast). Owner resolved from
     * the propagated x-user-id header (C-03). NOT_FOUND for a missing, not-visible or malformed id.
     */
    getAlert: handleUnaryCall<GetAlertRequest, Alert>;
    /**
     * Register (or upsert) a Web Push subscription for the calling user.
     * The owner is resolved from the propagated x-user-id metadata header (C-03), never the body.
     */
    registerPushSubscription: handleUnaryCall<RegisterPushSubscriptionRequest, RegisterPushSubscriptionResponse>;
    /** Remove a Web Push subscription by its endpoint (the browser proves possession via getSubscription()). */
    unregisterPushSubscription: handleUnaryCall<UnregisterPushSubscriptionRequest, UnregisterPushSubscriptionResponse>;
    /**
     * Accept an event for at-least-once HTTPS delivery to callback_url. Internal callers only
     * (mTLS peer SAN). validate_only checks the URL and stores nothing.
     */
    fanoutWebhook: handleUnaryCall<FanoutWebhookRequest, FanoutWebhookResponse>;
}
export interface NotifyServiceClient extends Client {
    /** Emit an alert from any service */
    emitAlert(request: EmitAlertRequest, callback: (error: ServiceError | null, response: EmitAlertResponse) => void): ClientUnaryCall;
    emitAlert(request: EmitAlertRequest, metadata: Metadata, callback: (error: ServiceError | null, response: EmitAlertResponse) => void): ClientUnaryCall;
    emitAlert(request: EmitAlertRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: EmitAlertResponse) => void): ClientUnaryCall;
    /**
     * Server-streaming: subscribe to alerts matching filters
     * Server pushes alerts as they arrive — connection is long-lived
     */
    streamAlerts(request: StreamAlertsRequest, options?: Partial<CallOptions>): ClientReadableStream<Alert>;
    streamAlerts(request: StreamAlertsRequest, metadata?: Metadata, options?: Partial<CallOptions>): ClientReadableStream<Alert>;
    /** Acknowledge receipt of alert */
    acknowledgeAlert(request: AcknowledgeAlertRequest, callback: (error: ServiceError | null, response: AcknowledgeAlertResponse) => void): ClientUnaryCall;
    acknowledgeAlert(request: AcknowledgeAlertRequest, metadata: Metadata, callback: (error: ServiceError | null, response: AcknowledgeAlertResponse) => void): ClientUnaryCall;
    acknowledgeAlert(request: AcknowledgeAlertRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: AcknowledgeAlertResponse) => void): ClientUnaryCall;
    /** List historical alerts */
    listAlerts(request: ListAlertsRequest, callback: (error: ServiceError | null, response: ListAlertsResponse) => void): ClientUnaryCall;
    listAlerts(request: ListAlertsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListAlertsResponse) => void): ClientUnaryCall;
    listAlerts(request: ListAlertsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListAlertsResponse) => void): ClientUnaryCall;
    /**
     * Mark one or more alerts read for the calling user (feature 203). Owner resolved from the
     * propagated x-user-id header (C-03). Idempotent — re-marking preserves the original read_at.
     */
    markAlertRead(request: MarkAlertReadRequest, callback: (error: ServiceError | null, response: MarkAlertReadResponse) => void): ClientUnaryCall;
    markAlertRead(request: MarkAlertReadRequest, metadata: Metadata, callback: (error: ServiceError | null, response: MarkAlertReadResponse) => void): ClientUnaryCall;
    markAlertRead(request: MarkAlertReadRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: MarkAlertReadResponse) => void): ClientUnaryCall;
    /**
     * Get one alert visible to the calling user (targeted at them, or broadcast). Owner resolved from
     * the propagated x-user-id header (C-03). NOT_FOUND for a missing, not-visible or malformed id.
     */
    getAlert(request: GetAlertRequest, callback: (error: ServiceError | null, response: Alert) => void): ClientUnaryCall;
    getAlert(request: GetAlertRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Alert) => void): ClientUnaryCall;
    getAlert(request: GetAlertRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Alert) => void): ClientUnaryCall;
    /**
     * Register (or upsert) a Web Push subscription for the calling user.
     * The owner is resolved from the propagated x-user-id metadata header (C-03), never the body.
     */
    registerPushSubscription(request: RegisterPushSubscriptionRequest, callback: (error: ServiceError | null, response: RegisterPushSubscriptionResponse) => void): ClientUnaryCall;
    registerPushSubscription(request: RegisterPushSubscriptionRequest, metadata: Metadata, callback: (error: ServiceError | null, response: RegisterPushSubscriptionResponse) => void): ClientUnaryCall;
    registerPushSubscription(request: RegisterPushSubscriptionRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: RegisterPushSubscriptionResponse) => void): ClientUnaryCall;
    /** Remove a Web Push subscription by its endpoint (the browser proves possession via getSubscription()). */
    unregisterPushSubscription(request: UnregisterPushSubscriptionRequest, callback: (error: ServiceError | null, response: UnregisterPushSubscriptionResponse) => void): ClientUnaryCall;
    unregisterPushSubscription(request: UnregisterPushSubscriptionRequest, metadata: Metadata, callback: (error: ServiceError | null, response: UnregisterPushSubscriptionResponse) => void): ClientUnaryCall;
    unregisterPushSubscription(request: UnregisterPushSubscriptionRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: UnregisterPushSubscriptionResponse) => void): ClientUnaryCall;
    /**
     * Accept an event for at-least-once HTTPS delivery to callback_url. Internal callers only
     * (mTLS peer SAN). validate_only checks the URL and stores nothing.
     */
    fanoutWebhook(request: FanoutWebhookRequest, callback: (error: ServiceError | null, response: FanoutWebhookResponse) => void): ClientUnaryCall;
    fanoutWebhook(request: FanoutWebhookRequest, metadata: Metadata, callback: (error: ServiceError | null, response: FanoutWebhookResponse) => void): ClientUnaryCall;
    fanoutWebhook(request: FanoutWebhookRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: FanoutWebhookResponse) => void): ClientUnaryCall;
}
export declare const NotifyServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): NotifyServiceClient;
    service: typeof NotifyServiceService;
    serviceName: string;
};
type Builtin = Date | Function | Uint8Array | string | number | boolean | undefined;
export type DeepPartial<T> = T extends Builtin ? T : T extends globalThis.Array<infer U> ? globalThis.Array<DeepPartial<U>> : T extends ReadonlyArray<infer U> ? ReadonlyArray<DeepPartial<U>> : T extends {} ? {
    [K in keyof T]?: DeepPartial<T[K]>;
} : Partial<T>;
type KeysOfUnion<T> = T extends T ? keyof T : never;
export type Exact<P, I extends P> = P extends Builtin ? P : P & {
    [K in keyof P]: Exact<P[K], I[K]>;
} & {
    [K in Exclude<keyof I, KeysOfUnion<P>>]: never;
};
export interface MessageFns<T> {
    encode(message: T, writer?: BinaryWriter): BinaryWriter;
    decode(input: BinaryReader | Uint8Array, length?: number): T;
    fromJSON(object: any): T;
    toJSON(message: T): unknown;
    create<I extends Exact<DeepPartial<T>, I>>(base?: I): T;
    fromPartial<I extends Exact<DeepPartial<T>, I>>(object: I): T;
}
export {};
