import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

import { BaseResolver, createConfig, lintDocument, makeDocumentFromString, stringifyYaml } from '@redocly/openapi-core';

const contractPath = fileURLToPath(new URL('../../docs/api/openapi.yaml', import.meta.url));
const source = readFileSync(contractPath, 'utf8');

const config = await createConfig({
  rules: {
    struct: 'error',
    'no-unresolved-refs': 'error',
    'no-invalid-media-type-examples': 'error',
    'no-invalid-parameter-examples': 'error',
    'no-invalid-schema-examples': 'error',
  },
});

// The contract is self-contained. Follow local JSON pointers, but never load an
// external file or URL supplied by a pull request.
class InlineContractResolver extends BaseResolver {
  async loadExternalRef() {
    throw new Error('Use only references within the OpenAPI document.');
  }
}

function assertV1Servers(servers, context) {
  const urls = Array.isArray(servers) ? servers.map((server) => server?.url) : [];
  assert.deepEqual(urls, ['/api/v1'], `${context} must use only the /api/v1 server`);
}

function assertPathItemServers(item, context) {
  if (item.servers !== undefined) assertV1Servers(item.servers, context);
  for (const method of ['get', 'put', 'post', 'delete', 'options', 'head', 'patch', 'trace']) {
    if (item[method]?.servers !== undefined) {
      assertV1Servers(item[method].servers, `${method.toUpperCase()} ${context}`);
    }
  }
}

async function checkContract(yaml) {
  const document = makeDocumentFromString(yaml, contractPath);
  const { parsed } = document;
  assert.match(parsed?.openapi ?? '', /^3\.1\.\d+$/, 'Expected an OpenAPI 3.1.x document');

  const problems = await lintDocument({
    document,
    config,
    externalRefResolver: new InlineContractResolver(),
  });
  assert.equal(problems.length, 0, problems.map(({ ruleId, message, location }) =>
    `${location[0]?.pointer ?? '#'}: [${ruleId}] ${message}`).join('\n'));

  assertV1Servers(parsed.servers, 'The API');
  for (const [path, item] of Object.entries(parsed.paths ?? {})) {
    // OpenAPI appends paths to the server URL, so avoid silently producing /api/v1/api/v1.
    assert.doesNotMatch(path, /^(?:\/api)?\/v1(?:\/|$)/, `Path ${path} must be relative to the /api/v1 server`);
    assertPathItemServers(item, path);
  }
  for (const [name, item] of Object.entries(parsed.components?.pathItems ?? {})) {
    assertPathItemServers(item, `path item ${name}`);
  }
}

function modifiedContract(modify) {
  const contract = makeDocumentFromString(source, contractPath).parsed;
  modify(contract);
  return stringifyYaml(contract);
}

test('the Money Manager OpenAPI contract and its examples are valid', async () => {
  await checkContract(source);
});

test('rejects a version outside OpenAPI 3.1 and an invalid document structure', async () => {
  await assert.rejects(checkContract(modifiedContract((api) => { api.openapi = '3.0.3'; })), /OpenAPI 3\.1/);
  await assert.rejects(checkContract(modifiedContract((api) => { delete api.info.title; })), /\[struct\].*title/);
});

test('rejects a changed or overridden /api/v1 prefix', async () => {
  for (const url of ['/v1', '/api/v2']) {
    await assert.rejects(checkContract(modifiedContract((api) => { api.servers[0].url = url; })), /The API must use only the \/api\/v1 server/);
  }
  await assert.rejects(checkContract(modifiedContract((api) => {
    api.paths['/health'].get.servers = [{ url: '/api/v2' }];
  })), /GET \/health must use only the \/api\/v1 server/);
  await assert.rejects(checkContract(modifiedContract((api) => {
    api.paths['/api/v1/health'] = api.paths['/health'];
    delete api.paths['/health'];
  })), /Path \/api\/v1\/health must be relative/);
});

test('rejects server overrides in a referenced path item', async () => {
  await assert.rejects(checkContract(modifiedContract((api) => {
    api.components.pathItems = { Health: api.paths['/health'] };
    api.components.pathItems.Health.get.servers = [{ url: '/api/v2' }];
    api.paths['/health'] = { $ref: '#/components/pathItems/Health' };
  })), /GET path item Health must use only the \/api\/v1 server/);
});

test('rejects a transfer request example that fails its JSON Schema condition', async () => {
  await assert.rejects(checkContract(modifiedContract((api) => {
    delete api.paths['/transactions'].post.requestBody.content['application/json'].example.destinationAccountId;
  })), /\[no-invalid-media-type-examples\].*destinationAccountId/);
});

test('rejects an invalid example on a shared response', async () => {
  await assert.rejects(checkContract(modifiedContract((api) => {
    api.components.responses.Unauthenticated.content['application/json'].example.code = 401;
  })), /\[no-invalid-media-type-examples\]/);
});

test('rejects unresolved and external schema references', async () => {
  for (const ref of ['#/components/schemas/Missing', 'https://example.invalid/schema.yaml']) {
    await assert.rejects(checkContract(modifiedContract((api) => {
      api.components.responses.Unauthenticated.content['application/json'].schema.$ref = ref;
    })), /\[no-unresolved-refs\]/);
  }
});
