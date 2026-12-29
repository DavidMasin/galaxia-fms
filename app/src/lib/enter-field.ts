import { router } from 'expo-router';

// Goes to the field's own screens and leaves the ones that led there: nobody goes back to a sign-in they have done.
export function enterField() {
  if (router.canDismiss()) {
    router.dismissAll();
  }
  router.replace('/field');
}
