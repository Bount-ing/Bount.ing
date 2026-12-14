<script setup lang="ts">
useHead({ title: 'Missions · Bount.ing' })

const PAGE = 50
const route = useRoute()
const f = reactive({
  source: String(route.query.source ?? ''),
  pays: route.query.pays === undefined ? '1' : String(route.query.pays),
  min: String(route.query.min ?? ''),
  asset: String(route.query.asset ?? ''),
  q: String(route.query.q ?? ''),
  sort: String(route.query.sort ?? 'reward'),
  offset: 0,
})
const search = ref(f.q)
let timer: ReturnType<typeof setTimeout> | undefined
watch(search, v => { clearTimeout(timer); timer = setTimeout(() => { f.q = v; f.offset = 0 }, 300) })
watch(() => [f.source, f.pays, f.min, f.asset, f.sort], () => { f.offset = 0 })

const query = computed(() => {
  const q: Record<string, string | number> = { limit: PAGE, offset: f.offset, sort: f.sort }
  if (f.source) q.source = f.source
  if (f.pays === '1') q.pays = 1
  if (f.min) q.min = f.min
  if (f.asset) q.asset = f.asset
  if (f.q.trim()) q.q = f.q.trim()
  return q
})

const { data, error, status } = await useApi<{ total: number, missions: Mission[], sources: Record<string, string> }>('/api/missions', { key: 'missions', query })
// Platform names come with the list, so they never reach a signed-out visitor.
const labels = ref<Record<string, string>>({})
watch(data, d => { if (d?.sources) labels.value = d.sources }, { immediate: true })
const signedOut = computed(() => error.value?.statusCode === 401)
const pages = computed(() => Math.max(1, Math.ceil((data.value?.total ?? 0) / PAGE)))
const page = computed(() => Math.floor(f.offset / PAGE) + 1)
function go(p: number) {
  f.offset = (p - 1) * PAGE
  if (import.meta.client) window.scrollTo({ top: 0 })
}
const assets = ['web', 'api', 'mobile', 'source', 'hardware', 'other']
</script>

<template>
  <section v-if="signedOut" class="wall">
    <h1>The list is for signed-in hunters</h1>
    <p class="lead">It is free: your email and a 6-digit code, nothing else.</p>
    <NuxtLink to="/join" class="cta">Sign in</NuxtLink>
  </section>

  <section v-else-if="error" class="wall">
    <h1>The list did not load</h1>
    <p class="lead">Please try again in a minute.</p>
  </section>

  <section v-else>
    <h1>Missions</h1>
    <form class="filters" @submit.prevent>
      <label>Platform
        <select v-model="f.source">
          <option value="">All</option>
          <option v-for="(label, key) in labels" :key="key" :value="key">{{ label }}</option>
        </select>
      </label>
      <label>Asset
        <select v-model="f.asset">
          <option value="">Any</option>
          <option v-for="a in assets" :key="a" :value="a">{{ a }}</option>
        </select>
      </label>
      <label>Top reward at least
        <input v-model="f.min" type="number" min="0" step="500" inputmode="numeric" placeholder="0">
      </label>
      <label>Sort
        <select v-model="f.sort">
          <option value="reward">Largest reward</option>
          <option value="new">Newest here</option>
        </select>
      </label>
      <label class="wide">Search
        <input v-model="search" type="search" maxlength="100" placeholder="Program name">
      </label>
      <label class="inline">
        <input v-model="f.pays" type="checkbox" true-value="1" false-value="0"> Pays cash only
      </label>
    </form>

    <p class="note count" aria-live="polite">
      <template v-if="data">{{ data.total.toLocaleString('en') }} {{ data.total === 1 ? 'mission' : 'missions' }}</template>
      <template v-if="status === 'pending'"> · loading…</template>
    </p>

    <ul v-if="data && data.missions.length" class="missions">
      <li v-for="m in data.missions" :key="m.id" class="mission">
        <div class="m-main">
          <a :href="m.url" rel="noopener" target="_blank" class="m-title">{{ m.title }}</a>
          <span class="m-src">{{ labels[m.source] ?? m.source }}</span>
        </div>
        <div class="m-reward" :class="{ unpaid: !m.pays_cash }">{{ reward(m) }}</div>
        <div class="m-meta">
          <span>{{ m.scope_count }} {{ m.scope_count === 1 ? 'target' : 'targets' }}</span>
          <span v-for="a in m.asset_types" :key="a" class="chip">{{ a }}</span>
        </div>
        <p class="m-rule">
          {{ checkedBy(m) }}. {{ agentRule(m) }}<template v-if="m.agents_source_url">
            (<a :href="m.agents_source_url" rel="noopener" target="_blank">its rule</a><template v-if="m.agents_read_at">, read {{ m.agents_read_at }}</template>)</template>.
        </p>
      </li>
    </ul>
    <p v-else-if="data" class="muted">Nothing matches. Loosen a filter.</p>

    <nav v-if="pages > 1" class="pager">
      <button type="button" class="back" :disabled="page === 1" @click="go(page - 1)">← Previous</button>
      <span class="note">Page {{ page }} of {{ pages }}</span>
      <button type="button" class="back" :disabled="page === pages" @click="go(page + 1)">Next →</button>
    </nav>
    <p class="note">Currencies are not converted: a € and a $ reward are sorted by their number.</p>
  </section>
</template>
