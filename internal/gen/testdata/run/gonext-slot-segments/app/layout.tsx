export default function Root({ children, side, badge }: { children: React.ReactNode; side: React.ReactNode; badge: React.ReactNode }) {
  return <html><body><main>{children}</main><aside>{side}</aside><footer>{badge}</footer></body></html>
}
