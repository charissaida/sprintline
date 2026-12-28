<script lang="ts">
  import { theme } from '$lib/theme.svelte'
  import { Toaster as Sonner, type ToasterProps } from 'svelte-sonner'
  let props: ToasterProps = $props()
</script>

<Sonner
  theme={theme.value}
  position="bottom-right"
  closeButton
  toastOptions={{ closeButtonAriaLabel: "Tutup pemberitahuan" }}
  style="--normal-bg: var(--color-foreground); --normal-text: var(--color-background); --normal-border: var(--color-foreground); --success-bg: var(--color-foreground); --success-text: var(--color-background); --success-border: var(--color-foreground); --error-bg: var(--color-mark); --error-text: var(--color-primary-foreground); --error-border: var(--color-mark); --border-radius: 0.5rem; --font-family: inherit"
  richColors
  containerAriaLabel="Pemberitahuan"
  {...props}
/>
