import logo from "../../../cmd/linker-app/build/logo.svg";

export function LogoMark({ size = 36 }: { size?: number }) {
  return <img src={logo} width={size} height={size} alt="" draggable={false} />;
}
