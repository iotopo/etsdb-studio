import { onBeforeUnmount, ref, watch } from "vue";
import { Service } from "./mygo";
import { errorText, type Connection } from "./feature-api";

export function usePermissions(
  connection: () => Connection,
  connected: () => boolean,
  database = () => "",
  table = () => "",
) {
  const actions = ref<string[]>([]);
  const error = ref("");
  let request = 0;
  watch(
    () => [connection(), connected(), database(), table()] as const,
    async () => {
      const current = ++request;
      actions.value = [];
      error.value = "";
      if (!connected()) return;
      try {
        const result = await Service.permissions(
          ...connection(),
          database(),
          table(),
        );
        if (current === request) actions.value = result ?? [];
      } catch (reason) {
        if (current === request) error.value = errorText(reason);
      }
    },
    { immediate: true },
  );
  onBeforeUnmount(() => {
    request++;
  });
  return { can: (action: string) => actions.value.includes(action), error };
}
