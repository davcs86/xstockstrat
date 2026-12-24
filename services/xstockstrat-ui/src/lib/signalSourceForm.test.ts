import { describe, expect, it } from 'vitest';
import {
  EMPTY_SOURCE_FORM,
  SOURCE_TYPES,
  buildConfigJson,
  formFromSource,
  isAttachmentType,
  isAuthWebsiteType,
  isEmailType,
  isLinkedEmailType,
  isMcpClientType,
  isMediatedType,
  isWebsiteType,
  manageRequestOf,
  parseWeight,
  resolveExtractionInstructions,
  validateSourceForm,
  type SourceFormState,
} from './signalSourceForm';

const form = (patch: Partial<SourceFormState>): SourceFormState => ({
  ...EMPTY_SOURCE_FORM,
  ...patch,
});

describe('source type predicates', () => {
  it('sort every type into the fields it shows', () => {
    const shown = (is: (t: string) => boolean) => SOURCE_TYPES.filter(is);
    expect(shown(isEmailType)).toEqual([
      'simple_email',
      'email_attachment',
      'linked_email',
      'mediated_simple_email',
      'mediated_email_attachment',
      'mediated_linked_email',
    ]);
    expect(shown(isWebsiteType)).toEqual([
      'simple_website',
      'authenticated_website',
      'mediated_simple_website',
      'mediated_authenticated_website',
    ]);
    expect(shown(isAttachmentType)).toEqual(['email_attachment', 'mediated_email_attachment']);
    expect(shown(isLinkedEmailType)).toEqual(['linked_email', 'mediated_linked_email']);
    expect(shown(isAuthWebsiteType)).toEqual([
      'authenticated_website',
      'mediated_authenticated_website',
    ]);
    expect(shown(isMcpClientType)).toEqual(['mcp_client']);
    expect(shown(isMediatedType)).toHaveLength(5);
  });
});

describe('buildConfigJson', () => {
  it('splits and trims the patterns of an email source', () => {
    expect(
      buildConfigJson(
        form({
          sourceType: 'linked_email',
          senderPatterns: ' a@x.com , ,b@x.com',
          subjectPatterns: 'Daily',
          urlPatterns: 'https://x/*',
        }),
      ),
    ).toEqual({
      sender_patterns: ['a@x.com', 'b@x.com'],
      subject_patterns: ['Daily'],
      url_patterns: ['https://x/*'],
    });
  });

  it('gives an attachment source its MIME types and a website its address and selector', () => {
    expect(
      buildConfigJson(form({ sourceType: 'email_attachment', attachmentMimeTypes: 'text/csv' })),
    ).toMatchObject({ attachment_mime_types: ['text/csv'] });
    expect(
      buildConfigJson(
        form({ sourceType: 'simple_website', url: 'https://x', scrapeSelector: 'tr' }),
      ),
    ).toEqual({ url: 'https://x', scrape_selector: 'tr' });
  });

  it('never carries the bearer of an MCP client', () => {
    const cfg = buildConfigJson(
      form({
        sourceType: 'mcp_client',
        mcpEndpoint: 'https://mcp.example/mcp',
        mcpTool: 'get_signals',
        bearerToken: 'sk-secret',
      }),
    );
    expect(cfg).toEqual({ mcp_endpoint: 'https://mcp.example/mcp', mcp_tool: 'get_signals' });
    expect(JSON.stringify(cfg)).not.toContain('sk-secret');
  });
});

describe('formFromSource', () => {
  it('fills the form from the stored source and leaves both secret fields empty', () => {
    const loaded = formFromSource({
      slug: 'whales',
      displayName: 'Whales',
      sourceType: 'authenticated_website',
      extractorModule: 'app.x',
      active: false,
      configJson: { url: 'https://x', scrape_selector: 'tr', sender_patterns: ['a', 'b'] },
      reliabilityWeight: 0.4,
      extractionInstructions: '',
    });
    expect(loaded).toMatchObject({
      slug: 'whales',
      active: false,
      url: 'https://x',
      scrapeSelector: 'tr',
      senderPatterns: 'a, b',
      reliabilityWeight: '0.4',
      credentialsRef: '',
      bearerToken: '',
    });
  });
});

describe('parseWeight', () => {
  it.each([
    ['0', 0],
    ['1', 1],
    ['0.6', 0.6],
    ['0,6', 0.6],
  ])('takes %s', (text, weight) => expect(parseWeight(text)).toBe(weight));

  it.each(['', ' ', '1.5', '-0.1', 'abc'])('refuses %j', (text) =>
    expect(parseWeight(text)).toBeUndefined(),
  );
});

describe('resolveExtractionInstructions', () => {
  it('sends nothing for a source that is not mediated', () => {
    expect(resolveExtractionInstructions(form({ extractionInstructions: 'x' }), true)).toEqual({
      value: '',
      masked: false,
    });
  });

  it('requires instructions on a new mediated source, and refuses blanks', () => {
    const blank = form({ sourceType: 'mediated_simple_email', extractionInstructions: '   ' });
    expect(resolveExtractionInstructions(blank, true).error).toBe(
      'Extraction instructions are required',
    );
  });

  it('leaves an untouched empty legacy value out of an update', () => {
    const legacy = form({ sourceType: 'mediated_simple_email' });
    expect(resolveExtractionInstructions(legacy, false)).toEqual({ value: '', masked: false });
  });

  it('counts code points against the limit', () => {
    const at = form({
      sourceType: 'mediated_simple_email',
      extractionInstructions: '😀'.repeat(16000),
    });
    expect(resolveExtractionInstructions(at, true).masked).toBe(true);
    const over = { ...at, extractionInstructions: 'x'.repeat(16001) };
    expect(resolveExtractionInstructions(over, true).error).toBe(
      'Extraction instructions must be at most 16,000 characters',
    );
  });
});

describe('validateSourceForm', () => {
  it('lets a default form through', () => {
    expect(validateSourceForm(EMPTY_SOURCE_FORM, true)).toEqual({});
  });

  it('names every field that blocks the save', () => {
    expect(
      validateSourceForm(form({ sourceType: 'mcp_client', reliabilityWeight: '2' }), true),
    ).toEqual({
      reliabilityWeight: 'Reliability weight must be a number in [0, 1]',
      bearerToken: 'A bearer token is required to register an MCP client source',
    });
  });

  it('asks no bearer of an edit', () => {
    expect(validateSourceForm(form({ sourceType: 'mcp_client' }), false)).toEqual({});
  });
});

describe('manageRequestOf', () => {
  it('registers without a mask', () => {
    const request = manageRequestOf(form({ slug: 'a', reliabilityWeight: '0.6' }), true);
    expect(request).toMatchObject({
      operation: 'register',
      source: { slug: 'a', reliabilityWeight: 0.6 },
    });
    expect(request).not.toHaveProperty('updateMask');
    expect(request).not.toHaveProperty('credentialsRef');
  });

  it('updates with a mask that leaves out a secret that was not typed again', () => {
    const request = manageRequestOf(
      form({ slug: 'a', sourceType: 'authenticated_website' }),
      false,
    );
    expect(request).toMatchObject({
      operation: 'update',
      updateMask: {
        paths: [
          'display_name',
          'source_type',
          'extractor_module',
          'config_json',
          'reliability_weight',
        ],
      },
    });
  });

  it('names the secret and the instructions in the mask when they were typed', () => {
    const request = manageRequestOf(
      form({
        slug: 'a',
        sourceType: 'mediated_authenticated_website',
        credentialsRef: 'secret.mine',
        extractionInstructions: 'Buy on a sweep',
      }),
      false,
    );
    expect(request).toMatchObject({ credentialsRef: 'secret.mine' });
    expect((request as { updateMask: { paths: string[] } }).updateMask.paths).toEqual(
      expect.arrayContaining(['credentials_ref', 'extraction_instructions']),
    );
  });
});
