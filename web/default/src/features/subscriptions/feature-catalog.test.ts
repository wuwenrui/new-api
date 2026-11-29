import { afterEach, describe, expect, test, vi } from 'vitest'

import {
  fetchPluginCatalog,
  isPluginFeatureKey,
  isValidPluginId,
  mergePluginItems,
  parsePolicies,
} from './feature-catalog'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('isValidPluginId', () => {
  // Same cases as setting/operation_setting TestValidateSubscriptionFeatureAccessPolicies,
  // so the admin form never offers an id the backend rejects on save.
  test.each([
    ['lawyer-wk', true],
    ['a.b-c', true],
    ['a'.repeat(64), true],
    ['a', false],
    ['', false],
    ['Lawyer', false],
    ['a,b', false],
    ['a..b', false],
    ['-ab', false],
    ['a'.repeat(65), false],
  ])('%s -> %s', (id, expected) => {
    expect(isValidPluginId(id)).toBe(expected)
  })
})

describe('isPluginFeatureKey', () => {
  test('only the plugin: prefix counts', () => {
    expect(isPluginFeatureKey('plugin:lawyer-wk')).toBe(true)
    expect(isPluginFeatureKey('roundtable')).toBe(false)
  })
})

describe('mergePluginItems', () => {
  test('keeps catalog names and adds configured ids missing from the catalog', () => {
    const merged = mergePluginItems(
      [{ id: 'lawyer-wk', name: 'WK' }],
      ['lawyer-wk', 'old-plugin', 'old-plugin']
    )
    expect(merged).toEqual([
      { id: 'lawyer-wk', name: 'WK' },
      { id: 'old-plugin', name: 'old-plugin' },
    ])
  })
})

describe('parsePolicies', () => {
  test('returns the object and falls back to empty on anything else', () => {
    expect(parsePolicies('{"plugin:a.b":"subscription"}')).toEqual({
      'plugin:a.b': 'subscription',
    })
    expect(parsePolicies('')).toEqual({})
    expect(parsePolicies('[1]')).toEqual({})
    expect(parsePolicies('not json')).toEqual({})
  })
})

describe('fetchPluginCatalog', () => {
  test('drops invalid ids and defaults the name to the id', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        plugins: [
          { id: 'lawyer-wk', name: 'WK' },
          { id: 'lawyer-memos' },
          { id: 'Bad Id', name: 'x' },
          { name: 'no id' },
        ],
      }),
    })
    vi.stubGlobal('fetch', fetchMock)

    await expect(fetchPluginCatalog()).resolves.toEqual([
      { id: 'lawyer-wk', name: 'WK' },
      { id: 'lawyer-memos', name: 'lawyer-memos' },
    ])
    expect(fetchMock).toHaveBeenCalledWith('/lc-plugins/index.json', {
      cache: 'no-cache',
    })
  })

  test('missing index or network failure yields an empty list', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false }))
    await expect(fetchPluginCatalog()).resolves.toEqual([])
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
    await expect(fetchPluginCatalog()).resolves.toEqual([])
  })
})
