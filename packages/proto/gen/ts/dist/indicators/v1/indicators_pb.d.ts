import type { GenEnum, GenFile, GenMessage, GenService } from "@bufbuild/protobuf/codegenv2";
import type { FieldMask, Timestamp, Value } from "@bufbuild/protobuf/wkt";
import type { TemplateMeta, TemplateOperation, TemplateOrigin, Timeframe, TimeRange } from "../../common/v1/common_pb";
import type { JsonObject, Message } from "@bufbuild/protobuf";
/**
 * Describes the file indicators/v1/indicators.proto.
 */
export declare const file_indicators_v1_indicators: GenFile;
/**
 * @generated from message xstockstrat.indicators.v1.ComputeIndicatorRequest
 */
export type ComputeIndicatorRequest = Message<"xstockstrat.indicators.v1.ComputeIndicatorRequest"> & {
    /**
     * "SMA", "EMA", "RSI", "MACD", "BB", "ATR", "VWAP"
     *
     * @generated from field: string indicator = 1;
     */
    indicator: string;
    /**
     * input time-series values
     *
     * @generated from field: repeated double values = 2;
     */
    values: number[];
    /**
     * e.g. {"period": 14}
     *
     * @generated from field: map<string, double> params = 3;
     */
    params: {
        [key: string]: number;
    };
    /**
     * @generated from field: xstockstrat.common.v1.TimeRange range = 4;
     */
    range?: TimeRange | undefined;
    /**
     * @generated from field: string symbol = 5;
     */
    symbol: string;
    /**
     * DEPRECATED: ignored by the server.
     *
     * @generated from field: string timeframe = 6 [deprecated = true];
     * @deprecated
     */
    timeframe: string;
    /**
     * accepted but ignored by the server; carried for contract parity with BatchGetBarsRequest
     *
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe_enum = 7;
     */
    timeframeEnum: Timeframe;
};
/**
 * Describes the message xstockstrat.indicators.v1.ComputeIndicatorRequest.
 * Use `create(ComputeIndicatorRequestSchema)` to create a new message.
 */
export declare const ComputeIndicatorRequestSchema: GenMessage<ComputeIndicatorRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.ComputeIndicatorResponse
 */
export type ComputeIndicatorResponse = Message<"xstockstrat.indicators.v1.ComputeIndicatorResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.IndicatorPoint result = 1;
     */
    result: IndicatorPoint[];
    /**
     * @generated from field: string indicator = 2;
     */
    indicator: string;
    /**
     * @generated from field: map<string, double> params_used = 3;
     */
    paramsUsed: {
        [key: string]: number;
    };
};
/**
 * Describes the message xstockstrat.indicators.v1.ComputeIndicatorResponse.
 * Use `create(ComputeIndicatorResponseSchema)` to create a new message.
 */
export declare const ComputeIndicatorResponseSchema: GenMessage<ComputeIndicatorResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.IndicatorPoint
 */
export type IndicatorPoint = Message<"xstockstrat.indicators.v1.IndicatorPoint"> & {
    /**
     * @generated from field: google.protobuf.Timestamp time = 1;
     */
    time?: Timestamp | undefined;
    /**
     * @generated from field: double value = 2;
     */
    value: number;
    /**
     * e.g. MACD has signal, histogram
     *
     * @generated from field: map<string, double> extra = 3;
     */
    extra: {
        [key: string]: number;
    };
};
/**
 * Describes the message xstockstrat.indicators.v1.IndicatorPoint.
 * Use `create(IndicatorPointSchema)` to create a new message.
 */
export declare const IndicatorPointSchema: GenMessage<IndicatorPoint>;
/**
 * @generated from message xstockstrat.indicators.v1.ExecuteFormulaRequest
 */
export type ExecuteFormulaRequest = Message<"xstockstrat.indicators.v1.ExecuteFormulaRequest"> & {
    /**
     * registered formula ID, or...
     *
     * @generated from field: string formula_id = 1;
     */
    formulaId: string;
    /**
     * ...inline Python source (one of these required)
     *
     * @generated from field: string formula_source = 2;
     */
    formulaSource: string;
    /**
     * data passed to formula as `data` variable
     *
     * @generated from field: google.protobuf.Struct input_data = 3;
     */
    inputData?: JsonObject | undefined;
    /**
     * extra env vars (non-secret)
     *
     * @generated from field: map<string, string> env = 4;
     */
    env: {
        [key: string]: string;
    };
    /**
     * 0 = use config value
     *
     * @generated from field: int32 timeout_ms_override = 5;
     */
    timeoutMsOverride: number;
    /**
     * 0 = use config value
     *
     * @generated from field: int64 memory_bytes_override = 6;
     */
    memoryBytesOverride: bigint;
    /**
     * parameter VALUES, separate from input_data
     *
     * @generated from field: google.protobuf.Struct input_params = 7;
     */
    inputParams?: JsonObject | undefined;
    /**
     * Declared parameter DEFINITIONS used to validate input_params and apply defaults
     * for inline formula_source runs (authoring "Run" with an unsaved buffer). Ignored
     * when formula_id is set — saved formulas use their stored definitions instead.
     *
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaParameter parameters = 8;
     */
    parameters: FormulaParameter[];
};
/**
 * Describes the message xstockstrat.indicators.v1.ExecuteFormulaRequest.
 * Use `create(ExecuteFormulaRequestSchema)` to create a new message.
 */
export declare const ExecuteFormulaRequestSchema: GenMessage<ExecuteFormulaRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.ExecuteFormulaResponse
 */
export type ExecuteFormulaResponse = Message<"xstockstrat.indicators.v1.ExecuteFormulaResponse"> & {
    /**
     * @generated from field: bool success = 1;
     */
    success: boolean;
    /**
     * @generated from field: google.protobuf.Struct output = 2;
     */
    output?: JsonObject | undefined;
    /**
     * @generated from field: string stdout = 3;
     */
    stdout: string;
    /**
     * @generated from field: string stderr = 4;
     */
    stderr: string;
    /**
     * @generated from field: int64 execution_ms = 5;
     */
    executionMs: bigint;
    /**
     * @generated from field: int64 memory_used_bytes = 6;
     */
    memoryUsedBytes: bigint;
    /**
     * @generated from field: string error = 7;
     */
    error: string;
    /**
     * @generated from field: xstockstrat.indicators.v1.SandboxExitReason exit_reason = 8;
     */
    exitReason: SandboxExitReason;
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.ParameterValidationError parameter_errors = 9;
     */
    parameterErrors: ParameterValidationError[];
};
/**
 * Describes the message xstockstrat.indicators.v1.ExecuteFormulaResponse.
 * Use `create(ExecuteFormulaResponseSchema)` to create a new message.
 */
export declare const ExecuteFormulaResponseSchema: GenMessage<ExecuteFormulaResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.FormulaParameter
 */
export type FormulaParameter = Message<"xstockstrat.indicators.v1.FormulaParameter"> & {
    /**
     * Python identifier; key in `params`
     *
     * @generated from field: string name = 1;
     */
    name: string;
    /**
     * @generated from field: xstockstrat.indicators.v1.ParameterType type = 2;
     */
    type: ParameterType;
    /**
     * @generated from field: google.protobuf.Value default_value = 3;
     */
    defaultValue?: Value | undefined;
    /**
     * @generated from field: string description = 4;
     */
    description: string;
    /**
     * @generated from field: bool required = 5;
     */
    required: boolean;
    /**
     * numeric params only
     *
     * @generated from field: optional double min = 6;
     */
    min?: number | undefined;
    /**
     * numeric params only
     *
     * @generated from field: optional double max = 7;
     */
    max?: number | undefined;
};
/**
 * Describes the message xstockstrat.indicators.v1.FormulaParameter.
 * Use `create(FormulaParameterSchema)` to create a new message.
 */
export declare const FormulaParameterSchema: GenMessage<FormulaParameter>;
/**
 * A declared output series a formula emits. The primary series is always "value"
 * (implicit — need not be declared). Each additional FormulaOutput names a series
 * addressable in strategy rules as "<ref_name>.<name>". Declaring outputs lets the
 * analysis service validate strategy rules and the sandbox enforce that the formula
 * actually produces every declared series.
 *
 * @generated from message xstockstrat.indicators.v1.FormulaOutput
 */
export type FormulaOutput = Message<"xstockstrat.indicators.v1.FormulaOutput"> & {
    /**
     * series key; valid Python identifier, unique per formula
     *
     * @generated from field: string name = 1;
     */
    name: string;
    /**
     * human-readable description shown in authoring UIs
     *
     * @generated from field: string description = 2;
     */
    description: string;
};
/**
 * Describes the message xstockstrat.indicators.v1.FormulaOutput.
 * Use `create(FormulaOutputSchema)` to create a new message.
 */
export declare const FormulaOutputSchema: GenMessage<FormulaOutput>;
/**
 * @generated from message xstockstrat.indicators.v1.ParameterValidationError
 */
export type ParameterValidationError = Message<"xstockstrat.indicators.v1.ParameterValidationError"> & {
    /**
     * @generated from field: string name = 1;
     */
    name: string;
    /**
     * @generated from field: string reason = 2;
     */
    reason: string;
};
/**
 * Describes the message xstockstrat.indicators.v1.ParameterValidationError.
 * Use `create(ParameterValidationErrorSchema)` to create a new message.
 */
export declare const ParameterValidationErrorSchema: GenMessage<ParameterValidationError>;
/**
 * @generated from message xstockstrat.indicators.v1.FormulaDefinition
 */
export type FormulaDefinition = Message<"xstockstrat.indicators.v1.FormulaDefinition"> & {
    /**
     * @generated from field: string formula_id = 1;
     */
    formulaId: string;
    /**
     * @generated from field: string name = 2;
     */
    name: string;
    /**
     * @generated from field: string description = 3;
     */
    description: string;
    /**
     * @generated from field: string source = 4;
     */
    source: string;
    /**
     * @generated from field: string author = 5;
     */
    author: string;
    /**
     * @generated from field: google.protobuf.Timestamp created_at = 6;
     */
    createdAt?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp updated_at = 7;
     */
    updatedAt?: Timestamp | undefined;
    /**
     * DEPRECATED: ignored, formulas are private to their author (feature 224); always false.
     *
     * @generated from field: bool is_public = 8 [deprecated = true];
     * @deprecated
     */
    isPublic: boolean;
    /**
     * expected input keys and types
     *
     * @generated from field: map<string, string> input_schema = 9;
     */
    inputSchema: {
        [key: string]: string;
    };
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaParameter parameters = 10;
     */
    parameters: FormulaParameter[];
    /**
     * declared output series (beyond implicit "value")
     *
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaOutput outputs = 11;
     */
    outputs: FormulaOutput[];
    /**
     * bars of warm-up before this formula's outputs are valid (feature 064)
     *
     * @generated from field: int32 warmup_period = 12;
     */
    warmupPeriod: number;
    /**
     * true = soft-deleted (feature 086): still evaluable for strategies that already reference it
     * (GetFormula/ExecuteFormula stay deleted-agnostic), hidden from ListFormulas, and not updatable.
     *
     * @generated from field: bool deleted = 13;
     */
    deleted: boolean;
    /**
     * Non-empty = a fundamentals-only formula fed only these metrics as ExecuteFormula input_data
     * scalars, never OHLCV closes (feature 200); the category marker (no separate flag).
     *
     * @generated from field: repeated xstockstrat.indicators.v1.FundamentalMetric fundamental_inputs = 14;
     */
    fundamentalInputs: FundamentalMetric[];
    /**
     * set when instantiated from a template (feature 224)
     *
     * @generated from field: xstockstrat.common.v1.TemplateOrigin origin = 15;
     */
    origin?: TemplateOrigin | undefined;
};
/**
 * Describes the message xstockstrat.indicators.v1.FormulaDefinition.
 * Use `create(FormulaDefinitionSchema)` to create a new message.
 */
export declare const FormulaDefinitionSchema: GenMessage<FormulaDefinition>;
/**
 * @generated from message xstockstrat.indicators.v1.ListIndicatorsRequest
 */
export type ListIndicatorsRequest = Message<"xstockstrat.indicators.v1.ListIndicatorsRequest"> & {};
/**
 * Describes the message xstockstrat.indicators.v1.ListIndicatorsRequest.
 * Use `create(ListIndicatorsRequestSchema)` to create a new message.
 */
export declare const ListIndicatorsRequestSchema: GenMessage<ListIndicatorsRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.ListIndicatorsResponse
 */
export type ListIndicatorsResponse = Message<"xstockstrat.indicators.v1.ListIndicatorsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.IndicatorMeta indicators = 1;
     */
    indicators: IndicatorMeta[];
};
/**
 * Describes the message xstockstrat.indicators.v1.ListIndicatorsResponse.
 * Use `create(ListIndicatorsResponseSchema)` to create a new message.
 */
export declare const ListIndicatorsResponseSchema: GenMessage<ListIndicatorsResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.IndicatorMeta
 */
export type IndicatorMeta = Message<"xstockstrat.indicators.v1.IndicatorMeta"> & {
    /**
     * @generated from field: string name = 1;
     */
    name: string;
    /**
     * @generated from field: string description = 2;
     */
    description: string;
    /**
     * @generated from field: repeated string required_params = 3;
     */
    requiredParams: string[];
    /**
     * @generated from field: repeated string optional_params = 4;
     */
    optionalParams: string[];
};
/**
 * Describes the message xstockstrat.indicators.v1.IndicatorMeta.
 * Use `create(IndicatorMetaSchema)` to create a new message.
 */
export declare const IndicatorMetaSchema: GenMessage<IndicatorMeta>;
/**
 * @generated from message xstockstrat.indicators.v1.RegisterFormulaRequest
 */
export type RegisterFormulaRequest = Message<"xstockstrat.indicators.v1.RegisterFormulaRequest"> & {
    /**
     * @generated from field: string name = 1;
     */
    name: string;
    /**
     * @generated from field: string description = 2;
     */
    description: string;
    /**
     * @generated from field: string source = 3;
     */
    source: string;
    /**
     * DEPRECATED: ignored, formulas are private to their author (feature 224).
     *
     * @generated from field: bool is_public = 4 [deprecated = true];
     * @deprecated
     */
    isPublic: boolean;
    /**
     * @generated from field: map<string, string> input_schema = 5;
     */
    inputSchema: {
        [key: string]: string;
    };
    /**
     * DEPRECATED: ignored; author is the x-user-id header (feature 224).
     *
     * @generated from field: string author = 6 [deprecated = true];
     * @deprecated
     */
    author: string;
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaParameter parameters = 7;
     */
    parameters: FormulaParameter[];
    /**
     * declared output series (beyond implicit "value")
     *
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaOutput outputs = 8;
     */
    outputs: FormulaOutput[];
    /**
     * bars of warm-up before this formula's outputs are valid (feature 064)
     *
     * @generated from field: int32 warmup_period = 9;
     */
    warmupPeriod: number;
    /**
     * non-empty = fundamentals-only formula (feature 200)
     *
     * @generated from field: repeated xstockstrat.indicators.v1.FundamentalMetric fundamental_inputs = 10;
     */
    fundamentalInputs: FundamentalMetric[];
};
/**
 * Describes the message xstockstrat.indicators.v1.RegisterFormulaRequest.
 * Use `create(RegisterFormulaRequestSchema)` to create a new message.
 */
export declare const RegisterFormulaRequestSchema: GenMessage<RegisterFormulaRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.RegisterFormulaResponse
 */
export type RegisterFormulaResponse = Message<"xstockstrat.indicators.v1.RegisterFormulaResponse"> & {
    /**
     * @generated from field: string formula_id = 1;
     */
    formulaId: string;
};
/**
 * Describes the message xstockstrat.indicators.v1.RegisterFormulaResponse.
 * Use `create(RegisterFormulaResponseSchema)` to create a new message.
 */
export declare const RegisterFormulaResponseSchema: GenMessage<RegisterFormulaResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.GetFormulaRequest
 */
export type GetFormulaRequest = Message<"xstockstrat.indicators.v1.GetFormulaRequest"> & {
    /**
     * @generated from field: string formula_id = 1;
     */
    formulaId: string;
};
/**
 * Describes the message xstockstrat.indicators.v1.GetFormulaRequest.
 * Use `create(GetFormulaRequestSchema)` to create a new message.
 */
export declare const GetFormulaRequestSchema: GenMessage<GetFormulaRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.ListFormulasRequest
 */
export type ListFormulasRequest = Message<"xstockstrat.indicators.v1.ListFormulasRequest"> & {
    /**
     * owner selector honoured only for an ADMIN caller; ignored otherwise (feature 224)
     *
     * @generated from field: string author_filter = 1;
     */
    authorFilter: string;
    /**
     * DEPRECATED: ignored, formulas are private to their author (feature 224).
     *
     * @generated from field: bool include_public = 2 [deprecated = true];
     * @deprecated
     */
    includePublic: boolean;
    /**
     * default 0 = no limit
     *
     * @generated from field: int32 page_size = 3;
     */
    pageSize: number;
    /**
     * default 0
     *
     * @generated from field: int32 page_offset = 4;
     */
    pageOffset: number;
};
/**
 * Describes the message xstockstrat.indicators.v1.ListFormulasRequest.
 * Use `create(ListFormulasRequestSchema)` to create a new message.
 */
export declare const ListFormulasRequestSchema: GenMessage<ListFormulasRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.ListFormulasResponse
 */
export type ListFormulasResponse = Message<"xstockstrat.indicators.v1.ListFormulasResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaDefinition formulas = 1;
     */
    formulas: FormulaDefinition[];
    /**
     * @generated from field: int32 total_count = 2;
     */
    totalCount: number;
};
/**
 * Describes the message xstockstrat.indicators.v1.ListFormulasResponse.
 * Use `create(ListFormulasResponseSchema)` to create a new message.
 */
export declare const ListFormulasResponseSchema: GenMessage<ListFormulasResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.UpdateFormulaRequest
 */
export type UpdateFormulaRequest = Message<"xstockstrat.indicators.v1.UpdateFormulaRequest"> & {
    /**
     * @generated from field: string formula_id = 1;
     */
    formulaId: string;
    /**
     * DEPRECATED: author identity resolved from the x-user-id header; must match formula.author, else PERMISSION_DENIED.
     *
     * @generated from field: string user_id = 2 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * @generated from field: string name = 3;
     */
    name: string;
    /**
     * @generated from field: string description = 4;
     */
    description: string;
    /**
     * @generated from field: string source = 5;
     */
    source: string;
    /**
     * DEPRECATED: ignored, formulas are private to their author (feature 224).
     *
     * @generated from field: bool is_public = 6 [deprecated = true];
     * @deprecated
     */
    isPublic: boolean;
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaParameter parameters = 7;
     */
    parameters: FormulaParameter[];
    /**
     * declared output series (beyond implicit "value")
     *
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaOutput outputs = 8;
     */
    outputs: FormulaOutput[];
    /**
     * bars of warm-up before this formula's outputs are valid (feature 064)
     *
     * @generated from field: int32 warmup_period = 9;
     */
    warmupPeriod: number;
    /**
     * AIP-161 partial update (feature 086). Absent = full replace (back-compat: the UI sends a full
     * payload every call). Present = merge only the named paths onto the stored row; unlisted fields
     * are preserved. Reject an update whose target formula is soft-deleted (FAILED_PRECONDITION).
     *
     * @generated from field: google.protobuf.FieldMask update_mask = 10;
     */
    updateMask?: FieldMask | undefined;
    /**
     * non-empty = fundamentals-only formula (feature 200)
     *
     * @generated from field: repeated xstockstrat.indicators.v1.FundamentalMetric fundamental_inputs = 11;
     */
    fundamentalInputs: FundamentalMetric[];
};
/**
 * Describes the message xstockstrat.indicators.v1.UpdateFormulaRequest.
 * Use `create(UpdateFormulaRequestSchema)` to create a new message.
 */
export declare const UpdateFormulaRequestSchema: GenMessage<UpdateFormulaRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.UpdateFormulaResponse
 */
export type UpdateFormulaResponse = Message<"xstockstrat.indicators.v1.UpdateFormulaResponse"> & {
    /**
     * @generated from field: xstockstrat.indicators.v1.FormulaDefinition formula = 1;
     */
    formula?: FormulaDefinition | undefined;
};
/**
 * Describes the message xstockstrat.indicators.v1.UpdateFormulaResponse.
 * Use `create(UpdateFormulaResponseSchema)` to create a new message.
 */
export declare const UpdateFormulaResponseSchema: GenMessage<UpdateFormulaResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.DeleteFormulaRequest
 */
export type DeleteFormulaRequest = Message<"xstockstrat.indicators.v1.DeleteFormulaRequest"> & {
    /**
     * @generated from field: string formula_id = 1;
     */
    formulaId: string;
    /**
     * DEPRECATED: author identity resolved from the x-user-id header; must match formula.author, else PERMISSION_DENIED.
     *
     * @generated from field: string user_id = 2 [deprecated = true];
     * @deprecated
     */
    userId: string;
};
/**
 * Describes the message xstockstrat.indicators.v1.DeleteFormulaRequest.
 * Use `create(DeleteFormulaRequestSchema)` to create a new message.
 */
export declare const DeleteFormulaRequestSchema: GenMessage<DeleteFormulaRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.DeleteFormulaResponse
 */
export type DeleteFormulaResponse = Message<"xstockstrat.indicators.v1.DeleteFormulaResponse"> & {
    /**
     * @generated from field: bool success = 1;
     */
    success: boolean;
};
/**
 * Describes the message xstockstrat.indicators.v1.DeleteFormulaResponse.
 * Use `create(DeleteFormulaResponseSchema)` to create a new message.
 */
export declare const DeleteFormulaResponseSchema: GenMessage<DeleteFormulaResponse>;
/**
 * feature 205 — the fundamental-metrics catalog for formula authoring (declare + test).
 *
 * @generated from message xstockstrat.indicators.v1.ListFundamentalMetricsRequest
 */
export type ListFundamentalMetricsRequest = Message<"xstockstrat.indicators.v1.ListFundamentalMetricsRequest"> & {};
/**
 * Describes the message xstockstrat.indicators.v1.ListFundamentalMetricsRequest.
 * Use `create(ListFundamentalMetricsRequestSchema)` to create a new message.
 */
export declare const ListFundamentalMetricsRequestSchema: GenMessage<ListFundamentalMetricsRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.FundamentalMetricInfo
 */
export type FundamentalMetricInfo = Message<"xstockstrat.indicators.v1.FundamentalMetricInfo"> & {
    /**
     * @generated from field: xstockstrat.indicators.v1.FundamentalMetric metric = 1;
     */
    metric: FundamentalMetric;
    /**
     * snake_case key the sandbox `data[...]` global exposes (e.g. "pe_ratio")
     *
     * @generated from field: string data_key = 2;
     */
    dataKey: string;
    /**
     * human-readable meaning
     *
     * @generated from field: string meaning = 3;
     */
    meaning: string;
};
/**
 * Describes the message xstockstrat.indicators.v1.FundamentalMetricInfo.
 * Use `create(FundamentalMetricInfoSchema)` to create a new message.
 */
export declare const FundamentalMetricInfoSchema: GenMessage<FundamentalMetricInfo>;
/**
 * @generated from message xstockstrat.indicators.v1.ListFundamentalMetricsResponse
 */
export type ListFundamentalMetricsResponse = Message<"xstockstrat.indicators.v1.ListFundamentalMetricsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.FundamentalMetricInfo metrics = 1;
     */
    metrics: FundamentalMetricInfo[];
};
/**
 * Describes the message xstockstrat.indicators.v1.ListFundamentalMetricsResponse.
 * Use `create(ListFundamentalMetricsResponseSchema)` to create a new message.
 */
export declare const ListFundamentalMetricsResponseSchema: GenMessage<ListFundamentalMetricsResponse>;
/**
 * feature 224 — formula template catalog.
 *
 * @generated from message xstockstrat.indicators.v1.FormulaTemplate
 */
export type FormulaTemplate = Message<"xstockstrat.indicators.v1.FormulaTemplate"> & {
    /**
     * @generated from field: xstockstrat.common.v1.TemplateMeta meta = 1;
     */
    meta?: TemplateMeta | undefined;
    /**
     * The deprecated is_public (4) and author (6) inside payload are ignored on instantiate: the
     * instance is private and its author is the instantiating caller's x-user-id.
     *
     * @generated from field: xstockstrat.indicators.v1.RegisterFormulaRequest payload = 2;
     */
    payload?: RegisterFormulaRequest | undefined;
};
/**
 * Describes the message xstockstrat.indicators.v1.FormulaTemplate.
 * Use `create(FormulaTemplateSchema)` to create a new message.
 */
export declare const FormulaTemplateSchema: GenMessage<FormulaTemplate>;
/**
 * @generated from message xstockstrat.indicators.v1.ListTemplatesRequest
 */
export type ListTemplatesRequest = Message<"xstockstrat.indicators.v1.ListTemplatesRequest"> & {};
/**
 * Describes the message xstockstrat.indicators.v1.ListTemplatesRequest.
 * Use `create(ListTemplatesRequestSchema)` to create a new message.
 */
export declare const ListTemplatesRequestSchema: GenMessage<ListTemplatesRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.ListTemplatesResponse
 */
export type ListTemplatesResponse = Message<"xstockstrat.indicators.v1.ListTemplatesResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.indicators.v1.FormulaTemplate templates = 1;
     */
    templates: FormulaTemplate[];
};
/**
 * Describes the message xstockstrat.indicators.v1.ListTemplatesResponse.
 * Use `create(ListTemplatesResponseSchema)` to create a new message.
 */
export declare const ListTemplatesResponseSchema: GenMessage<ListTemplatesResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.ManageTemplateRequest
 */
export type ManageTemplateRequest = Message<"xstockstrat.indicators.v1.ManageTemplateRequest"> & {
    /**
     * @generated from field: xstockstrat.common.v1.TemplateOperation operation = 1;
     */
    operation: TemplateOperation;
    /**
     * @generated from field: xstockstrat.indicators.v1.FormulaTemplate template = 2;
     */
    template?: FormulaTemplate | undefined;
};
/**
 * Describes the message xstockstrat.indicators.v1.ManageTemplateRequest.
 * Use `create(ManageTemplateRequestSchema)` to create a new message.
 */
export declare const ManageTemplateRequestSchema: GenMessage<ManageTemplateRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.InstantiateTemplateRequest
 */
export type InstantiateTemplateRequest = Message<"xstockstrat.indicators.v1.InstantiateTemplateRequest"> & {
    /**
     * @generated from field: string template_id = 1;
     */
    templateId: string;
    /**
     * Saga-only (internal, SAN-bound xstockstrat-analysis): copy several templates as hidden
     * pending rows under intent_id, resolved later by ResolveTemplateIntent.
     *
     * @generated from field: repeated string template_ids = 2;
     */
    templateIds: string[];
    /**
     * @generated from field: string intent_id = 3;
     */
    intentId: string;
};
/**
 * Describes the message xstockstrat.indicators.v1.InstantiateTemplateRequest.
 * Use `create(InstantiateTemplateRequestSchema)` to create a new message.
 */
export declare const InstantiateTemplateRequestSchema: GenMessage<InstantiateTemplateRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.InstantiateTemplateResponse
 */
export type InstantiateTemplateResponse = Message<"xstockstrat.indicators.v1.InstantiateTemplateResponse"> & {
    /**
     * @generated from field: xstockstrat.indicators.v1.FormulaDefinition formula = 1;
     */
    formula?: FormulaDefinition | undefined;
    /**
     * saga path: template_id -> new formula_id
     *
     * @generated from field: map<string, string> formula_ids_by_template = 2;
     */
    formulaIdsByTemplate: {
        [key: string]: string;
    };
};
/**
 * Describes the message xstockstrat.indicators.v1.InstantiateTemplateResponse.
 * Use `create(InstantiateTemplateResponseSchema)` to create a new message.
 */
export declare const InstantiateTemplateResponseSchema: GenMessage<InstantiateTemplateResponse>;
/**
 * @generated from message xstockstrat.indicators.v1.ResolveTemplateIntentRequest
 */
export type ResolveTemplateIntentRequest = Message<"xstockstrat.indicators.v1.ResolveTemplateIntentRequest"> & {
    /**
     * @generated from field: string intent_id = 1;
     */
    intentId: string;
    /**
     * true = make the pending copies visible; false = delete them
     *
     * @generated from field: bool commit = 2;
     */
    commit: boolean;
};
/**
 * Describes the message xstockstrat.indicators.v1.ResolveTemplateIntentRequest.
 * Use `create(ResolveTemplateIntentRequestSchema)` to create a new message.
 */
export declare const ResolveTemplateIntentRequestSchema: GenMessage<ResolveTemplateIntentRequest>;
/**
 * @generated from message xstockstrat.indicators.v1.ResolveTemplateIntentResponse
 */
export type ResolveTemplateIntentResponse = Message<"xstockstrat.indicators.v1.ResolveTemplateIntentResponse"> & {
    /**
     * @generated from field: int32 affected = 1;
     */
    affected: number;
};
/**
 * Describes the message xstockstrat.indicators.v1.ResolveTemplateIntentResponse.
 * Use `create(ResolveTemplateIntentResponseSchema)` to create a new message.
 */
export declare const ResolveTemplateIntentResponseSchema: GenMessage<ResolveTemplateIntentResponse>;
/**
 * @generated from enum xstockstrat.indicators.v1.SandboxExitReason
 */
export declare enum SandboxExitReason {
    /**
     * @generated from enum value: SANDBOX_EXIT_REASON_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: SANDBOX_EXIT_REASON_SUCCESS = 1;
     */
    SUCCESS = 1,
    /**
     * @generated from enum value: SANDBOX_EXIT_REASON_TIMEOUT = 2;
     */
    TIMEOUT = 2,
    /**
     * @generated from enum value: SANDBOX_EXIT_REASON_MEMORY_EXCEEDED = 3;
     */
    MEMORY_EXCEEDED = 3,
    /**
     * @generated from enum value: SANDBOX_EXIT_REASON_RUNTIME_ERROR = 4;
     */
    RUNTIME_ERROR = 4,
    /**
     * @generated from enum value: SANDBOX_EXIT_REASON_IMPORT_BLOCKED = 5;
     */
    IMPORT_BLOCKED = 5
}
/**
 * Describes the enum xstockstrat.indicators.v1.SandboxExitReason.
 */
export declare const SandboxExitReasonSchema: GenEnum<SandboxExitReason>;
/**
 * @generated from enum xstockstrat.indicators.v1.ParameterType
 */
export declare enum ParameterType {
    /**
     * @generated from enum value: PARAMETER_TYPE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: PARAMETER_TYPE_INT = 1;
     */
    INT = 1,
    /**
     * @generated from enum value: PARAMETER_TYPE_FLOAT = 2;
     */
    FLOAT = 2,
    /**
     * @generated from enum value: PARAMETER_TYPE_BOOL = 3;
     */
    BOOL = 3,
    /**
     * @generated from enum value: PARAMETER_TYPE_STRING = 4;
     */
    STRING = 4
}
/**
 * Describes the enum xstockstrat.indicators.v1.ParameterType.
 */
export declare const ParameterTypeSchema: GenEnum<ParameterType>;
/**
 * Closed set of the canonical fundamentals metrics a formula may declare as inputs (feature 200).
 * A non-empty FormulaDefinition.fundamental_inputs marks a formula as "fundamentals-only": the
 * analysis evaluator feeds it only these metrics (never OHLCV closes) and broadcasts its scalar
 * output. Names mirror marketdata.Fundamentals fields; the zero sentinel is invalid on write (C-04).
 *
 * @generated from enum xstockstrat.indicators.v1.FundamentalMetric
 */
export declare enum FundamentalMetric {
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_MARKET_CAP = 1;
     */
    MARKET_CAP = 1,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_PE_RATIO = 2;
     */
    PE_RATIO = 2,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_PB_RATIO = 3;
     */
    PB_RATIO = 3,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_DIVIDEND_YIELD = 4;
     */
    DIVIDEND_YIELD = 4,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_EPS = 5;
     */
    EPS = 5,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_BETA = 6;
     */
    BETA = 6,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_ROE = 7;
     */
    ROE = 7,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_DEBT_TO_EQUITY = 8;
     */
    DEBT_TO_EQUITY = 8,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_PRICE = 9;
     */
    PRICE = 9,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_YEAR_HIGH = 10;
     */
    YEAR_HIGH = 10,
    /**
     * @generated from enum value: FUNDAMENTAL_METRIC_YEAR_LOW = 11;
     */
    YEAR_LOW = 11
}
/**
 * Describes the enum xstockstrat.indicators.v1.FundamentalMetric.
 */
export declare const FundamentalMetricSchema: GenEnum<FundamentalMetric>;
/**
 * IndicatorsService — formula engine and sandboxed Python execution.
 * Sandbox timeout and memory limits are configured via xstockstrat-config.
 *
 * @generated from service xstockstrat.indicators.v1.IndicatorsService
 */
export declare const IndicatorsService: GenService<{
    /**
     * Compute a built-in indicator (e.g. SMA, EMA, RSI, MACD, BB)
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ComputeIndicator
     */
    computeIndicator: {
        methodKind: "unary";
        input: typeof ComputeIndicatorRequestSchema;
        output: typeof ComputeIndicatorResponseSchema;
    };
    /**
     * Execute a custom Python formula in a sandboxed environment
     * Timeout and memory cap sourced from config: indicators.sandbox.*
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ExecuteFormula
     */
    executeFormula: {
        methodKind: "unary";
        input: typeof ExecuteFormulaRequestSchema;
        output: typeof ExecuteFormulaResponseSchema;
    };
    /**
     * List available built-in indicators
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ListIndicators
     */
    listIndicators: {
        methodKind: "unary";
        input: typeof ListIndicatorsRequestSchema;
        output: typeof ListIndicatorsResponseSchema;
    };
    /**
     * Register a custom formula definition
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.RegisterFormula
     */
    registerFormula: {
        methodKind: "unary";
        input: typeof RegisterFormulaRequestSchema;
        output: typeof RegisterFormulaResponseSchema;
    };
    /**
     * Get a registered formula
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.GetFormula
     */
    getFormula: {
        methodKind: "unary";
        input: typeof GetFormulaRequestSchema;
        output: typeof FormulaDefinitionSchema;
    };
    /**
     * List formula definitions with optional author filter and pagination
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ListFormulas
     */
    listFormulas: {
        methodKind: "unary";
        input: typeof ListFormulasRequestSchema;
        output: typeof ListFormulasResponseSchema;
    };
    /**
     * Update a formula's name, description, source, or is_public flag
     * Returns PERMISSION_DENIED if user_id does not match author
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.UpdateFormula
     */
    updateFormula: {
        methodKind: "unary";
        input: typeof UpdateFormulaRequestSchema;
        output: typeof UpdateFormulaResponseSchema;
    };
    /**
     * Delete a formula by ID
     * Returns PERMISSION_DENIED if user_id does not match author
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.DeleteFormula
     */
    deleteFormula: {
        methodKind: "unary";
        input: typeof DeleteFormulaRequestSchema;
        output: typeof DeleteFormulaResponseSchema;
    };
    /**
     * List the available fundamental metrics for formula declarations (feature 205)
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ListFundamentalMetrics
     */
    listFundamentalMetrics: {
        methodKind: "unary";
        input: typeof ListFundamentalMetricsRequestSchema;
        output: typeof ListFundamentalMetricsResponseSchema;
    };
    /**
     * Template catalog (feature 224). List/read: any authenticated caller. Manage: ADMIN only.
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ListTemplates
     */
    listTemplates: {
        methodKind: "unary";
        input: typeof ListTemplatesRequestSchema;
        output: typeof ListTemplatesResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ManageTemplate
     */
    manageTemplate: {
        methodKind: "unary";
        input: typeof ManageTemplateRequestSchema;
        output: typeof FormulaTemplateSchema;
    };
    /**
     * Copies a formula template into a private formula owned by the x-user-id caller.
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.InstantiateTemplate
     */
    instantiateTemplate: {
        methodKind: "unary";
        input: typeof InstantiateTemplateRequestSchema;
        output: typeof InstantiateTemplateResponseSchema;
    };
    /**
     * Internal (SAN-bound xstockstrat-analysis): commits or aborts a strategy-template saga's copies.
     *
     * @generated from rpc xstockstrat.indicators.v1.IndicatorsService.ResolveTemplateIntent
     */
    resolveTemplateIntent: {
        methodKind: "unary";
        input: typeof ResolveTemplateIntentRequestSchema;
        output: typeof ResolveTemplateIntentResponseSchema;
    };
}>;
