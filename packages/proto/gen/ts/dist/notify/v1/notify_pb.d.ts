import type { GenEnum, GenFile, GenMessage, GenService } from "@bufbuild/protobuf/codegenv2";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import type { JsonObject, Message } from "@bufbuild/protobuf";
/**
 * Describes the file notify/v1/notify.proto.
 */
export declare const file_notify_v1_notify: GenFile;
/**
 * @generated from message xstockstrat.notify.v1.Alert
 */
export type Alert = Message<"xstockstrat.notify.v1.Alert"> & {
    /**
     * @generated from field: string alert_id = 1;
     */
    alertId: string;
    /**
     * @generated from field: xstockstrat.notify.v1.AlertSeverity severity = 2;
     */
    severity: AlertSeverity;
    /**
     * e.g. "trade", "risk", "system", "indicator"
     *
     * @generated from field: string category = 3;
     */
    category: string;
    /**
     * @generated from field: string title = 4;
     */
    title: string;
    /**
     * @generated from field: string body = 5;
     */
    body: string;
    /**
     * @generated from field: string source_service = 6;
     */
    sourceService: string;
    /**
     * empty = broadcast
     *
     * @generated from field: string target_user_id = 7;
     */
    targetUserId: string;
    /**
     * @generated from field: google.protobuf.Timestamp created_at = 8;
     */
    createdAt?: Timestamp | undefined;
    /**
     * arbitrary structured context
     *
     * @generated from field: google.protobuf.Struct context = 9;
     */
    context?: JsonObject | undefined;
    /**
     * @generated from field: repeated string tags = 10;
     */
    tags: string[];
    /**
     * @generated from field: bool acknowledged = 11;
     */
    acknowledged: boolean;
    /**
     * @generated from field: string correlation_id = 12;
     */
    correlationId: string;
    /**
     * Per-user read state (feature 203). Populated for the calling user on ListAlerts via a LEFT JOIN
     * on notify.alert_reads; StreamAlerts leaves read=false (proto3 default). read_at is absent when unread.
     *
     * @generated from field: bool read = 13;
     */
    read: boolean;
    /**
     * @generated from field: google.protobuf.Timestamp read_at = 14;
     */
    readAt?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.notify.v1.Alert.
 * Use `create(AlertSchema)` to create a new message.
 */
export declare const AlertSchema: GenMessage<Alert>;
/**
 * @generated from message xstockstrat.notify.v1.EmitAlertRequest
 */
export type EmitAlertRequest = Message<"xstockstrat.notify.v1.EmitAlertRequest"> & {
    /**
     * @generated from field: xstockstrat.notify.v1.AlertSeverity severity = 1;
     */
    severity: AlertSeverity;
    /**
     * @generated from field: string category = 2;
     */
    category: string;
    /**
     * @generated from field: string title = 3;
     */
    title: string;
    /**
     * @generated from field: string body = 4;
     */
    body: string;
    /**
     * @generated from field: string source_service = 5;
     */
    sourceService: string;
    /**
     * @generated from field: string target_user_id = 6;
     */
    targetUserId: string;
    /**
     * @generated from field: google.protobuf.Struct context = 7;
     */
    context?: JsonObject | undefined;
    /**
     * @generated from field: repeated string tags = 8;
     */
    tags: string[];
    /**
     * @generated from field: string correlation_id = 9;
     */
    correlationId: string;
};
/**
 * Describes the message xstockstrat.notify.v1.EmitAlertRequest.
 * Use `create(EmitAlertRequestSchema)` to create a new message.
 */
export declare const EmitAlertRequestSchema: GenMessage<EmitAlertRequest>;
/**
 * @generated from message xstockstrat.notify.v1.EmitAlertResponse
 */
export type EmitAlertResponse = Message<"xstockstrat.notify.v1.EmitAlertResponse"> & {
    /**
     * @generated from field: string alert_id = 1;
     */
    alertId: string;
    /**
     * @generated from field: google.protobuf.Timestamp created_at = 2;
     */
    createdAt?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.notify.v1.EmitAlertResponse.
 * Use `create(EmitAlertResponseSchema)` to create a new message.
 */
export declare const EmitAlertResponseSchema: GenMessage<EmitAlertResponse>;
/**
 * @generated from message xstockstrat.notify.v1.StreamAlertsRequest
 */
export type StreamAlertsRequest = Message<"xstockstrat.notify.v1.StreamAlertsRequest"> & {
    /**
     * DEPRECATED: ignored; the owner is resolved from the x-user-id header.
     *
     * @generated from field: string user_id = 1 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * filter by category; empty = all
     *
     * @generated from field: repeated string categories = 2;
     */
    categories: string[];
    /**
     * filter by severity; empty = all
     *
     * @generated from field: repeated xstockstrat.notify.v1.AlertSeverity severities = 3;
     */
    severities: AlertSeverity[];
    /**
     * @generated from field: bool include_acknowledged = 4;
     */
    includeAcknowledged: boolean;
};
/**
 * Describes the message xstockstrat.notify.v1.StreamAlertsRequest.
 * Use `create(StreamAlertsRequestSchema)` to create a new message.
 */
export declare const StreamAlertsRequestSchema: GenMessage<StreamAlertsRequest>;
/**
 * @generated from message xstockstrat.notify.v1.AcknowledgeAlertRequest
 */
export type AcknowledgeAlertRequest = Message<"xstockstrat.notify.v1.AcknowledgeAlertRequest"> & {
    /**
     * @generated from field: string alert_id = 1;
     */
    alertId: string;
    /**
     * DEPRECATED: ignored; the owner is resolved from the x-user-id header.
     *
     * @generated from field: string user_id = 2 [deprecated = true];
     * @deprecated
     */
    userId: string;
};
/**
 * Describes the message xstockstrat.notify.v1.AcknowledgeAlertRequest.
 * Use `create(AcknowledgeAlertRequestSchema)` to create a new message.
 */
export declare const AcknowledgeAlertRequestSchema: GenMessage<AcknowledgeAlertRequest>;
/**
 * @generated from message xstockstrat.notify.v1.AcknowledgeAlertResponse
 */
export type AcknowledgeAlertResponse = Message<"xstockstrat.notify.v1.AcknowledgeAlertResponse"> & {
    /**
     * @generated from field: bool success = 1;
     */
    success: boolean;
};
/**
 * Describes the message xstockstrat.notify.v1.AcknowledgeAlertResponse.
 * Use `create(AcknowledgeAlertResponseSchema)` to create a new message.
 */
export declare const AcknowledgeAlertResponseSchema: GenMessage<AcknowledgeAlertResponse>;
/**
 * @generated from message xstockstrat.notify.v1.ListAlertsRequest
 */
export type ListAlertsRequest = Message<"xstockstrat.notify.v1.ListAlertsRequest"> & {
    /**
     * DEPRECATED: ignored; the owner is resolved from the x-user-id header.
     *
     * @generated from field: string user_id = 1 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * @generated from field: repeated string categories = 2;
     */
    categories: string[];
    /**
     * @generated from field: int32 limit = 3;
     */
    limit: number;
    /**
     * @generated from field: string page_token = 4;
     */
    pageToken: string;
    /**
     * feature 203 — when true, return only alerts the calling user has not read
     *
     * @generated from field: bool unread_only = 5;
     */
    unreadOnly: boolean;
};
/**
 * Describes the message xstockstrat.notify.v1.ListAlertsRequest.
 * Use `create(ListAlertsRequestSchema)` to create a new message.
 */
export declare const ListAlertsRequestSchema: GenMessage<ListAlertsRequest>;
/**
 * @generated from message xstockstrat.notify.v1.ListAlertsResponse
 */
export type ListAlertsResponse = Message<"xstockstrat.notify.v1.ListAlertsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.notify.v1.Alert alerts = 1;
     */
    alerts: Alert[];
    /**
     * @generated from field: string next_page_token = 2;
     */
    nextPageToken: string;
    /**
     * feature 203 — count of the calling user's unread alerts
     *
     * @generated from field: int32 unread_count = 3;
     */
    unreadCount: number;
};
/**
 * Describes the message xstockstrat.notify.v1.ListAlertsResponse.
 * Use `create(ListAlertsResponseSchema)` to create a new message.
 */
export declare const ListAlertsResponseSchema: GenMessage<ListAlertsResponse>;
/**
 * @generated from message xstockstrat.notify.v1.MarkAlertReadRequest
 */
export type MarkAlertReadRequest = Message<"xstockstrat.notify.v1.MarkAlertReadRequest"> & {
    /**
     * Owner resolved from the propagated x-user-id header (C-03), never the body.
     *
     * @generated from field: repeated string alert_ids = 1;
     */
    alertIds: string[];
};
/**
 * Describes the message xstockstrat.notify.v1.MarkAlertReadRequest.
 * Use `create(MarkAlertReadRequestSchema)` to create a new message.
 */
export declare const MarkAlertReadRequestSchema: GenMessage<MarkAlertReadRequest>;
/**
 * @generated from message xstockstrat.notify.v1.MarkAlertReadResponse
 */
export type MarkAlertReadResponse = Message<"xstockstrat.notify.v1.MarkAlertReadResponse"> & {};
/**
 * Describes the message xstockstrat.notify.v1.MarkAlertReadResponse.
 * Use `create(MarkAlertReadResponseSchema)` to create a new message.
 */
export declare const MarkAlertReadResponseSchema: GenMessage<MarkAlertReadResponse>;
/**
 * @generated from message xstockstrat.notify.v1.GetAlertRequest
 */
export type GetAlertRequest = Message<"xstockstrat.notify.v1.GetAlertRequest"> & {
    /**
     * Owner resolved from the propagated x-user-id header (C-03), never the body.
     *
     * @generated from field: string alert_id = 1;
     */
    alertId: string;
};
/**
 * Describes the message xstockstrat.notify.v1.GetAlertRequest.
 * Use `create(GetAlertRequestSchema)` to create a new message.
 */
export declare const GetAlertRequestSchema: GenMessage<GetAlertRequest>;
/**
 * Web Push subscription registration (feature 165 — pwa-notifications).
 *
 * @generated from message xstockstrat.notify.v1.RegisterPushSubscriptionRequest
 */
export type RegisterPushSubscriptionRequest = Message<"xstockstrat.notify.v1.RegisterPushSubscriptionRequest"> & {
    /**
     * No user_id field — the owner is resolved from the propagated x-user-id metadata header (C-03),
     * never trusted from the request body.
     *
     * the push service endpoint URL (PushSubscription.endpoint)
     *
     * @generated from field: string endpoint = 1;
     */
    endpoint: string;
    /**
     * client public key (PushSubscription.keys.p256dh)
     *
     * @generated from field: string p256dh = 2;
     */
    p256dh: string;
    /**
     * client auth secret (PushSubscription.keys.auth)
     *
     * @generated from field: string auth = 3;
     */
    auth: string;
    /**
     * optional device label for debugging
     *
     * @generated from field: string user_agent = 4;
     */
    userAgent: string;
};
/**
 * Describes the message xstockstrat.notify.v1.RegisterPushSubscriptionRequest.
 * Use `create(RegisterPushSubscriptionRequestSchema)` to create a new message.
 */
export declare const RegisterPushSubscriptionRequestSchema: GenMessage<RegisterPushSubscriptionRequest>;
/**
 * @generated from message xstockstrat.notify.v1.RegisterPushSubscriptionResponse
 */
export type RegisterPushSubscriptionResponse = Message<"xstockstrat.notify.v1.RegisterPushSubscriptionResponse"> & {
    /**
     * @generated from field: string subscription_id = 1;
     */
    subscriptionId: string;
};
/**
 * Describes the message xstockstrat.notify.v1.RegisterPushSubscriptionResponse.
 * Use `create(RegisterPushSubscriptionResponseSchema)` to create a new message.
 */
export declare const RegisterPushSubscriptionResponseSchema: GenMessage<RegisterPushSubscriptionResponse>;
/**
 * @generated from message xstockstrat.notify.v1.UnregisterPushSubscriptionRequest
 */
export type UnregisterPushSubscriptionRequest = Message<"xstockstrat.notify.v1.UnregisterPushSubscriptionRequest"> & {
    /**
     * delete by endpoint only — no user_id (an endpoint is a possession-proven capability)
     *
     * @generated from field: string endpoint = 1;
     */
    endpoint: string;
};
/**
 * Describes the message xstockstrat.notify.v1.UnregisterPushSubscriptionRequest.
 * Use `create(UnregisterPushSubscriptionRequestSchema)` to create a new message.
 */
export declare const UnregisterPushSubscriptionRequestSchema: GenMessage<UnregisterPushSubscriptionRequest>;
/**
 * @generated from message xstockstrat.notify.v1.UnregisterPushSubscriptionResponse
 */
export type UnregisterPushSubscriptionResponse = Message<"xstockstrat.notify.v1.UnregisterPushSubscriptionResponse"> & {
    /**
     * @generated from field: bool deleted = 1;
     */
    deleted: boolean;
};
/**
 * Describes the message xstockstrat.notify.v1.UnregisterPushSubscriptionResponse.
 * Use `create(UnregisterPushSubscriptionResponseSchema)` to create a new message.
 */
export declare const UnregisterPushSubscriptionResponseSchema: GenMessage<UnregisterPushSubscriptionResponse>;
/**
 * @generated from message xstockstrat.notify.v1.FanoutWebhookRequest
 */
export type FanoutWebhookRequest = Message<"xstockstrat.notify.v1.FanoutWebhookRequest"> & {
    /**
     * @generated from field: string callback_url = 1;
     */
    callbackUrl: string;
    /**
     * @generated from field: string event_name = 2;
     */
    eventName: string;
    /**
     * @generated from field: google.protobuf.Struct payload = 3;
     */
    payload?: JsonObject | undefined;
    /**
     * @generated from field: string idempotency_key = 4;
     */
    idempotencyKey: string;
    /**
     * @generated from field: bool validate_only = 5;
     */
    validateOnly: boolean;
};
/**
 * Describes the message xstockstrat.notify.v1.FanoutWebhookRequest.
 * Use `create(FanoutWebhookRequestSchema)` to create a new message.
 */
export declare const FanoutWebhookRequestSchema: GenMessage<FanoutWebhookRequest>;
/**
 * @generated from message xstockstrat.notify.v1.FanoutWebhookResponse
 */
export type FanoutWebhookResponse = Message<"xstockstrat.notify.v1.FanoutWebhookResponse"> & {};
/**
 * Describes the message xstockstrat.notify.v1.FanoutWebhookResponse.
 * Use `create(FanoutWebhookResponseSchema)` to create a new message.
 */
export declare const FanoutWebhookResponseSchema: GenMessage<FanoutWebhookResponse>;
/**
 * @generated from enum xstockstrat.notify.v1.AlertSeverity
 */
export declare enum AlertSeverity {
    /**
     * @generated from enum value: ALERT_SEVERITY_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: ALERT_SEVERITY_INFO = 1;
     */
    INFO = 1,
    /**
     * @generated from enum value: ALERT_SEVERITY_WARNING = 2;
     */
    WARNING = 2,
    /**
     * @generated from enum value: ALERT_SEVERITY_ERROR = 3;
     */
    ERROR = 3,
    /**
     * @generated from enum value: ALERT_SEVERITY_CRITICAL = 4;
     */
    CRITICAL = 4
}
/**
 * Describes the enum xstockstrat.notify.v1.AlertSeverity.
 */
export declare const AlertSeveritySchema: GenEnum<AlertSeverity>;
/**
 * NotifyService — gRPC server-streaming alert delivery.
 * Services emit alerts via EmitAlert; subscribers receive via StreamAlerts.
 *
 * @generated from service xstockstrat.notify.v1.NotifyService
 */
export declare const NotifyService: GenService<{
    /**
     * Emit an alert from any service
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.EmitAlert
     */
    emitAlert: {
        methodKind: "unary";
        input: typeof EmitAlertRequestSchema;
        output: typeof EmitAlertResponseSchema;
    };
    /**
     * Server-streaming: subscribe to alerts matching filters
     * Server pushes alerts as they arrive — connection is long-lived
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.StreamAlerts
     */
    streamAlerts: {
        methodKind: "server_streaming";
        input: typeof StreamAlertsRequestSchema;
        output: typeof AlertSchema;
    };
    /**
     * Acknowledge receipt of alert
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.AcknowledgeAlert
     */
    acknowledgeAlert: {
        methodKind: "unary";
        input: typeof AcknowledgeAlertRequestSchema;
        output: typeof AcknowledgeAlertResponseSchema;
    };
    /**
     * List historical alerts
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.ListAlerts
     */
    listAlerts: {
        methodKind: "unary";
        input: typeof ListAlertsRequestSchema;
        output: typeof ListAlertsResponseSchema;
    };
    /**
     * Mark one or more alerts read for the calling user (feature 203). Owner resolved from the
     * propagated x-user-id header (C-03). Idempotent — re-marking preserves the original read_at.
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.MarkAlertRead
     */
    markAlertRead: {
        methodKind: "unary";
        input: typeof MarkAlertReadRequestSchema;
        output: typeof MarkAlertReadResponseSchema;
    };
    /**
     * Get one alert visible to the calling user (targeted at them, or broadcast). Owner resolved from
     * the propagated x-user-id header (C-03). NOT_FOUND for a missing, not-visible or malformed id.
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.GetAlert
     */
    getAlert: {
        methodKind: "unary";
        input: typeof GetAlertRequestSchema;
        output: typeof AlertSchema;
    };
    /**
     * Register (or upsert) a Web Push subscription for the calling user.
     * The owner is resolved from the propagated x-user-id metadata header (C-03), never the body.
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.RegisterPushSubscription
     */
    registerPushSubscription: {
        methodKind: "unary";
        input: typeof RegisterPushSubscriptionRequestSchema;
        output: typeof RegisterPushSubscriptionResponseSchema;
    };
    /**
     * Remove a Web Push subscription by its endpoint (the browser proves possession via getSubscription()).
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.UnregisterPushSubscription
     */
    unregisterPushSubscription: {
        methodKind: "unary";
        input: typeof UnregisterPushSubscriptionRequestSchema;
        output: typeof UnregisterPushSubscriptionResponseSchema;
    };
    /**
     * Accept an event for at-least-once HTTPS delivery to callback_url. Internal callers only
     * (mTLS peer SAN). validate_only checks the URL and stores nothing.
     *
     * @generated from rpc xstockstrat.notify.v1.NotifyService.FanoutWebhook
     */
    fanoutWebhook: {
        methodKind: "unary";
        input: typeof FanoutWebhookRequestSchema;
        output: typeof FanoutWebhookResponseSchema;
    };
}>;
