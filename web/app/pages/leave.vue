<script setup lang="ts">
// Deleting the account lives on the account page.
await navigateTo('/account', { redirectCode: 301 })
</script>

<template>
  <p><NuxtLink to="/account">Your account</NuxtLink></p>
</template>
