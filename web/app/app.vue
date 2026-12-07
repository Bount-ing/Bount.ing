<script setup lang="ts">
const route = useRoute()
// The sign-up screens show one question each and must fit a phone screen,
// so they drop the footer.
const bare = computed(() => route.path === '/join')
</script>

<template>
  <div class="shell">
    <header class="top">
      <NuxtLink to="/" class="brand">
        <img src="/logo-96.png" alt="" width="32" height="32">
        <span>Bount<b>.ing</b></span>
      </NuxtLink>
      <nav class="nav">
        <NuxtLink to="/missions">Missions</NuxtLink>
        <NuxtLink to="/account">Account</NuxtLink>
      </nav>
    </header>
    <main class="page">
      <NuxtPage />
    </main>
    <footer v-if="!bare" class="foot">
      <p>Program data: HackerOne, Bugcrowd, Intigriti and YesWeHack, through
        <a href="https://github.com/arkadiyt/bounty-targets-data" rel="noopener">bounty-targets-data</a> (MIT).
        Every mission links to its program; rules and scope live there.</p>
      <p><NuxtLink to="/privacy">Privacy</NuxtLink> ·
        <a href="https://github.com/Bount-ing/Bount.ing" rel="noopener">Source</a></p>
    </footer>
  </div>
</template>
