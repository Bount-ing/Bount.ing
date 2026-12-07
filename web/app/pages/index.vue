<script setup lang="ts">
// Public page: numbers only. Program names, platforms and links are shown
// once the account exists and its code is confirmed.
const { data: stats } = await useApi<Stats>('/api/stats')
onMounted(() => track(1))

const updated = computed(() => {
  const at = stats.value?.updated_at
  if (!at) return ''
  const min = Math.max(1, Math.round((Date.now() - new Date(at).getTime()) / 60000))
  return min < 60 ? `${min} min ago` : `${Math.round(min / 60)} h ago`
})
</script>

<template>
  <section class="hero">
    <h1 v-if="stats && stats.paying">{{ stats.paying.toLocaleString('en') }} paying bug bounty programs. One list.</h1>
    <h1 v-else>Paying bug bounty programs. One list.</h1>
    <p class="lead">Public bug bounty programs, refreshed every hour. Sort by reward, filter by what you
      test, open the program in one click.</p>
    <div class="cta-row">
      <NuxtLink to="/join" class="cta">See the full list</NuxtLink>
      <span class="note">Free. Your email and a 6-digit code, nothing else.</span>
    </div>
  </section>

  <section v-if="stats && stats.open" class="block">
    <dl class="figures">
      <div><dt>Open programs</dt><dd>{{ stats.open.toLocaleString('en') }}</dd></div>
      <div><dt>Pay cash</dt><dd>{{ stats.paying.toLocaleString('en') }}</dd></div>
      <div v-if="stats.top_reward"><dt>Top reward</dt><dd>{{ money(stats.top_reward, stats.top_currency) }}</dd></div>
      <div v-if="updated"><dt>Updated</dt><dd>{{ updated }}</dd></div>
    </dl>
  </section>

  <section class="block">
    <h2>What you get after the code</h2>
    <ol class="steps">
      <li>Every program by name, with its reward range and how many targets are in scope.</li>
      <li>Filters for what you test: web, API, mobile, source code, hardware.</li>
      <li>One click to the program, where its rules and scope live.</li>
    </ol>
  </section>
</template>
