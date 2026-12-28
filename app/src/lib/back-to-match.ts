import { router } from 'expo-router';

// Back to the match, at the top of its screen: that is where it is started, committed and discarded.
export function backToMatch() {
  router.dismissTo({ pathname: '/match', params: { top: String(Date.now()) } });
}
