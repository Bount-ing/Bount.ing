<script setup lang="ts">
const { data: stats } = await useApi<Stats>('/api/stats')
onMounted(() => track(1))
const more = computed(() => Math.max(0, (stats.value?.open ?? 0) - (stats.value?.samples.length ?? 0)))
</script>

<template>
  <section class="hero">
    <h1 v-if="stats && stats.paying">{{ stats.paying.toLocaleString('en') }} paying bug bounty programs. One list.</h1>
    <h1 v-else>Public bug bounty programs. One list.</h1>
    <p class="lead">The public programs of HackerOne, Bugcrowd, Intigriti and YesWeHack, refreshed every hour.
      Sort by reward, filter by what you test, then open the program on its platform.</p>
    <div class="cta-row">
      <NuxtLink to="/join" class="cta">See the full list</NuxtLink>
      <span class="note">Free. Your email and a 6-digit code, nothing else.</span>
    </div>
  </section>

  <section v-if="stats && stats.sources.length" class="block">
    <h2>What is in it</h2>
    <table class="grid">
      <thead><tr><th>Platform</th><th class="num">Open</th><th class="num">Paying</th><th class="num">Top reward</th></tr></thead>
      <tbody>
        <tr v-for="s in stats.sources" :key="s.source">
          <td>{{ s.label }}</td>
          <td class="num">{{ s.open }}</td>
          <td class="num">{{ s.paying }}</td>
          <td class="num">{{ money(s.top_reward, s.top_currency) || '—' }}</td>
        </tr>
      </tbody>
    </table>
  </section>

  <section v-if="stats && stats.samples.length" class="block">
    <h2>Five of them</h2>
    <ul class="missions">
      <li v-for="m in stats.samples" :key="m.id" class="mission">
        <div class="m-main">
          <a :href="m.url" rel="noopener" target="_blank" class="m-title">{{ m.title }}</a>
          <span class="m-src">{{ sourceLabels[m.source] ?? m.source }}</span>
        </div>
        <div class="m-reward">{{ reward(m) }}</div>
      </li>
    </ul>
    <p v-if="more" class="note">And {{ more.toLocaleString('en') }} more, with filters, once you
      <NuxtLink to="/join">sign in</NuxtLink>.</p>
  </section>
</template>
