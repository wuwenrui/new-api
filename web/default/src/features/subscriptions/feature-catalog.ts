/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

export type SubscriptionFeatureItem = {
  key: string
  labelKey: string
}

// Feature keys must match model.SubscriptionFeatureKeys on the backend.
// This catalog drives both the access-policy dialog and the plan editor.
export const SUBSCRIPTION_FEATURE_ITEMS: SubscriptionFeatureItem[] = [
  { key: 'wechat_bridge', labelKey: 'WeChat advanced features' },
  { key: 'wechat_article', labelKey: 'WeChat official account articles' },
  { key: 'roundtable', labelKey: 'Roundtable meeting' },
]

export const PLUGIN_FEATURE_PREFIX = 'plugin:'

// Mirrors the desktop manifest id rule: dot-separated [a-z0-9][a-z0-9-]*
// segments, 2-64 bytes (setting/operation_setting IsValidPluginID on the backend).
const PLUGIN_ID_SEGMENT = /^[a-z0-9][a-z0-9-]*$/

export function isValidPluginId(id: string): boolean {
  if (id.length < 2 || id.length > 64) return false
  return id.split('.').every((segment) => PLUGIN_ID_SEGMENT.test(segment))
}

export function isPluginFeatureKey(key: string): boolean {
  return key.startsWith(PLUGIN_FEATURE_PREFIX)
}

export type PluginCatalogItem = {
  id: string
  name: string
}

// The index is a public static file served next to the site; it does not exist
// in local development, so any failure yields an empty list.
export async function fetchPluginCatalog(): Promise<PluginCatalogItem[]> {
  try {
    const res = await fetch('/lc-plugins/index.json', { cache: 'no-cache' })
    if (!res.ok) return []
    const body = await res.json()
    if (!body || !Array.isArray(body.plugins)) return []
    return body.plugins
      .filter(
        (p: { id?: unknown }) =>
          typeof p?.id === 'string' && isValidPluginId(p.id)
      )
      .map((p: { id: string; name?: unknown }) => ({
        id: p.id,
        name: typeof p.name === 'string' && p.name ? p.name : p.id,
      }))
  } catch {
    return []
  }
}

// Union of the index, plugin ids already referenced (policy / plan) and ids
// added by hand, so nothing already configured is hidden or dropped on save.
export function mergePluginItems(
  catalog: PluginCatalogItem[],
  extraIds: string[]
): PluginCatalogItem[] {
  const items = new Map(catalog.map((p) => [p.id, p]))
  for (const id of extraIds) {
    if (!items.has(id)) items.set(id, { id, name: id })
  }
  return [...items.values()]
}

export const ACCESS_POLICIES_OPTION_KEY =
  'subscription_feature_setting.access_policies'

export function parsePolicies(raw: string): Record<string, string> {
  if (!raw) return {}
  try {
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as Record<string, string>
    }
  } catch {
    /* fall through to empty policies */
  }
  return {}
}
