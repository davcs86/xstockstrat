import type { JsonObject } from '@bufbuild/protobuf';
import { parseDecimal } from './orderShared';

// The register and edit form of a person's own signal source (/insights/signal-sources): its fields, what
// each source type shows, and the request a save sends. Pure, so the page only draws and submits.

export const SOURCE_TYPES = [
  'simple_email',
  'email_attachment',
  'linked_email',
  'simple_website',
  'authenticated_website',
  'mediated_simple_email',
  'mediated_email_attachment',
  'mediated_linked_email',
  'mediated_simple_website',
  'mediated_authenticated_website',
  'mcp_client',
] as const;

export type SourceType = (typeof SOURCE_TYPES)[number];

export interface SourceFormState {
  slug: string;
  displayName: string;
  sourceType: SourceType;
  extractorModule: string;
  active: boolean;
  senderPatterns: string;
  subjectPatterns: string;
  attachmentMimeTypes: string;
  urlPatterns: string;
  url: string;
  scrapeSelector: string;
  credentialsRef: string;
  reliabilityWeight: string;
  mcpEndpoint: string;
  mcpTool: string;
  /** Write-only: never filled from a stored source. */
  bearerToken: string;
  extractionInstructions: string;
  /** What the source was loaded with: an untouched empty legacy value is not sent on save. */
  loadedExtractionInstructions: string;
}

export const EMPTY_SOURCE_FORM: SourceFormState = {
  slug: '',
  displayName: '',
  sourceType: 'simple_email',
  extractorModule: '',
  active: true,
  senderPatterns: '',
  subjectPatterns: '',
  attachmentMimeTypes: '',
  urlPatterns: '',
  url: '',
  scrapeSelector: '',
  credentialsRef: '',
  reliabilityWeight: '1',
  mcpEndpoint: '',
  mcpTool: '',
  bearerToken: '',
  extractionInstructions: '',
  loadedExtractionInstructions: '',
};

export const EXTRACTION_INSTRUCTIONS_MAX_CHARS = 16000;

const baseType = (t: string) => t.replace(/^mediated_/, '');
export const isMediatedType = (t: string) => t.startsWith('mediated_');
export const isEmailType = (t: string) => baseType(t).endsWith('email') || isAttachmentType(t);
export const isWebsiteType = (t: string) => baseType(t).endsWith('website');
export const isAttachmentType = (t: string) => baseType(t) === 'email_attachment';
export const isLinkedEmailType = (t: string) => baseType(t) === 'linked_email';
export const isAuthWebsiteType = (t: string) => baseType(t) === 'authenticated_website';
export const isMcpClientType = (t: string) => t === 'mcp_client';

function splitPatterns(s: string): string[] {
  return s
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean);
}

/** The source's `config_json`. An MCP client's holds its endpoint and tool only: the bearer is NEVER here. */
export function buildConfigJson(form: SourceFormState): JsonObject {
  if (isEmailType(form.sourceType)) {
    const cfg: JsonObject = {
      sender_patterns: splitPatterns(form.senderPatterns),
      subject_patterns: splitPatterns(form.subjectPatterns),
    };
    if (isAttachmentType(form.sourceType)) {
      cfg.attachment_mime_types = splitPatterns(form.attachmentMimeTypes);
    }
    if (isLinkedEmailType(form.sourceType)) cfg.url_patterns = splitPatterns(form.urlPatterns);
    return cfg;
  }
  if (isWebsiteType(form.sourceType)) {
    return { url: form.url, scrape_selector: form.scrapeSelector };
  }
  if (isMcpClientType(form.sourceType)) {
    return { mcp_endpoint: form.mcpEndpoint, mcp_tool: form.mcpTool };
  }
  return {};
}

/** The form of a stored source. Its secrets are not read back: both secret fields start empty. */
export function formFromSource(src: {
  slug: string;
  displayName: string;
  sourceType: string;
  extractorModule: string;
  active: boolean;
  configJson?: JsonObject;
  reliabilityWeight?: number;
  extractionInstructions: string;
}): SourceFormState {
  const cfg = src.configJson ?? {};
  const list = (v: unknown) => (Array.isArray(v) ? v.join(', ') : String(v ?? ''));
  return {
    ...EMPTY_SOURCE_FORM,
    slug: src.slug,
    displayName: src.displayName,
    sourceType: src.sourceType as SourceType,
    extractorModule: src.extractorModule,
    active: src.active,
    senderPatterns: list(cfg.sender_patterns),
    subjectPatterns: list(cfg.subject_patterns),
    attachmentMimeTypes: list(cfg.attachment_mime_types),
    urlPatterns: list(cfg.url_patterns),
    url: String(cfg.url ?? ''),
    scrapeSelector: String(cfg.scrape_selector ?? ''),
    reliabilityWeight: String(src.reliabilityWeight ?? 1.0),
    mcpEndpoint: String(cfg.mcp_endpoint ?? ''),
    mcpTool: String(cfg.mcp_tool ?? ''),
    extractionInstructions: src.extractionInstructions,
    loadedExtractionInstructions: src.extractionInstructions,
  };
}

/** A reliability weight as typed: a number in [0, 1], or undefined when it is not one. */
export function parseWeight(text: string): number | undefined {
  const weight = parseDecimal(text);
  return Number.isNaN(weight) || weight > 1 ? undefined : weight;
}

/**
 * What a save does with the instructions: the value to send, whether an update names the field in its
 * mask, or the message that blocks the save.
 */
export function resolveExtractionInstructions(
  form: SourceFormState,
  isNew: boolean,
): { value: string; masked: boolean; error?: string } {
  if (!isMediatedType(form.sourceType)) return { value: '', masked: false };
  const value = form.extractionInstructions;
  const untouchedLegacy = !isNew && form.loadedExtractionInstructions === '' && value === '';
  if (untouchedLegacy) return { value: '', masked: false };
  if (value.trim() === '') {
    return { value: '', masked: false, error: 'Extraction instructions are required' };
  }
  // Code points, as ingest counts them (String.length counts UTF-16 units).
  if (Array.from(value).length > EXTRACTION_INSTRUCTIONS_MAX_CHARS) {
    return {
      value: '',
      masked: false,
      error: 'Extraction instructions must be at most 16,000 characters',
    };
  }
  return { value, masked: true };
}

export type SourceFormErrors = {
  reliabilityWeight?: string;
  extractionInstructions?: string;
  bearerToken?: string;
};

/** The messages that block a save; an empty object when it may be sent. */
export function validateSourceForm(form: SourceFormState, isNew: boolean): SourceFormErrors {
  const errors: SourceFormErrors = {};
  if (parseWeight(form.reliabilityWeight) === undefined) {
    errors.reliabilityWeight = 'Reliability weight must be a number in [0, 1]';
  }
  const instructions = resolveExtractionInstructions(form, isNew).error;
  if (instructions) errors.extractionInstructions = instructions;
  if (isNew && isMcpClientType(form.sourceType) && !form.bearerToken.trim()) {
    errors.bearerToken = 'A bearer token is required to register an MCP client source';
  }
  return errors;
}

/** The source a save sends, of a form `validateSourceForm` let through. */
export function sourceOf(form: SourceFormState, isNew: boolean) {
  return {
    slug: form.slug,
    displayName: form.displayName,
    sourceType: form.sourceType,
    extractorModule: form.extractorModule,
    active: form.active,
    configJson: buildConfigJson(form),
    reliabilityWeight: parseWeight(form.reliabilityWeight) ?? 1,
    extractionInstructions: resolveExtractionInstructions(form, isNew).value,
  };
}

/**
 * The `ManageSignalSource` request of a save. An update names its fields in a mask, so a secret that was not
 * typed again is PRESERVED: `credentials_ref` is in it only when one was typed. `active` and `slug` never are.
 */
export function manageRequestOf(form: SourceFormState, isNew: boolean) {
  const base = {
    source: sourceOf(form, isNew),
    ...(form.credentialsRef ? { credentialsRef: form.credentialsRef } : {}),
  };
  if (isNew) return { ...base, operation: 'register' };
  return {
    ...base,
    operation: 'update',
    updateMask: {
      paths: [
        'display_name',
        'source_type',
        'extractor_module',
        'config_json',
        'reliability_weight',
        ...(form.credentialsRef ? ['credentials_ref'] : []),
        ...(resolveExtractionInstructions(form, isNew).masked ? ['extraction_instructions'] : []),
      ],
    },
  };
}
