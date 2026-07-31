import { motion, useReducedMotion, type HTMLMotionProps } from 'framer-motion'
import { cn } from '../../lib/cn'
export function Card({ className, children, ...props }: HTMLMotionProps<'div'>) {
  const reduced = useReducedMotion()
  return <motion.div initial={reduced ? false : { opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} whileHover={reduced ? undefined : { y: -2 }} transition={{ duration: .22 }} className={cn('rounded-xl border border-[var(--border)] bg-[var(--panel)] p-5 shadow-[var(--shadow)]', className)} {...props}>{children}</motion.div>
}
